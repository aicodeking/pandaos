package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	uffdioRegister  = 0xC020AA00
	uffdioWake      = 0x8010AA02
	uffdioCopy      = 0xC028AA03
	uffdioZeropage  = 0xC020AA04
	uffdioUnprotect = 0xC018AA06 // UFFDIO_WRITEPROTECT with mode 0

	uffdRegisterBoth = 1 | 2 // missing pages and writes to protected ones
	uffdCopyWP       = 2     // UFFDIO_COPY_MODE_WP
	uffdFaultWP      = 2

	uffdEventPagefault = 0x12
	uffdEventRemove    = 0x15
	uffdMsgLen         = 32

	pagerChunk = 256 << 10 // of the working set per copy: a fault waits for one at most
	pagerRetry = 50 * time.Microsecond
	pagerFree  = 1024 // faults served without write protection, see keepClean: a start has fewer
	// Every fault that waits for the disk holds a thread, and the VM's cgroup has 256
	// (pids.max), while KVM alone may wait for 64 pages per vCPU. The Go runtime aborts
	// when it cannot start a thread. The queue is longer than the faults a VM can have.
	pagerWorkers = 16
	pagerCopiers = 2 // of the working set
	pagerQueue   = 1 << 16
	pagerSettle  = 10 * time.Second // after the working set: then it gives back what only the start needed

	pagerPatience = 2 * time.Second // with a host or cgroup that has no memory; then the pager ends, and so the VM

	pagerFirstLayer = 7        // fd
	pagerMaxMsg     = 64 << 10 // Firecracker's description of the guest memory

	pollIn           = 1
	madvPopulateRead = 22
)

var uffdDev = "/dev/userfaultfd" // tests take it away

// StartPager runs a pager for vmm in the VM's cgroup. It inherits the listening socket,
// the memory file, its hot layers and a pidfd of the VMM, so it opens nothing itself:
// it starts in namespaces of its own and locks itself up before it reads any of them.
func (p realProcs) StartPager(v VM, root string, ws []pageRange, layers []*memLayer, cluster, uid, gid, vmm int) (int, error) {
	if !p.cfg.cgroupLimits || p.cfg.CgroupParent == "" {
		return 0, errors.New("needs the VM's cgroup")
	}
	if p.cfg.Jailer == "" {
		return 0, errors.New("needs the jailer")
	}
	if _, err := os.Stat(uffdDev); err != nil {
		return 0, err // the jailer puts it into the jail; without it Firecracker could not load
	}
	self, err := os.Executable()
	if err != nil {
		return 0, err
	}
	cg, err := os.Open(filepath.Join(cgroupRoot, p.cfg.CgroupParent, v.ID))
	if err != nil {
		return 0, err
	}
	defer cg.Close()
	mem, err := openJail(filepath.Join(root, memFile), os.O_RDONLY)
	if err != nil {
		return 0, err
	}
	defer mem.Close()
	sock, err := pagerListener(filepath.Join(root, pagerSock), uid, gid)
	if err != nil {
		return 0, err
	}
	defer sock.Close()
	vmDir := filepath.Dir(filepath.Dir(filepath.Dir(root)))
	logf, err := os.OpenFile(filepath.Join(vmDir, "firecracker.log"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return 0, err
	}
	defer logf.Close()
	faults, err := os.OpenFile(filepath.Join(vmDir, pagerLog), os.O_WRONLY|os.O_CREATE|os.O_TRUNC|os.O_APPEND, 0o600)
	if err != nil {
		return 0, err
	}
	defer faults.Close()
	jail := filepath.Join(p.cfg.RunDir, pagerJail)
	if err := os.MkdirAll(jail, 0o555); err != nil {
		return 0, err
	}
	vmmFD, _, e := syscall.Syscall(sysPidfdOpen, uintptr(vmm), 0, 0)
	if e != 0 {
		return 0, fmt.Errorf("pidfd_open: %w", e)
	}
	life := os.NewFile(vmmFD, "vmm")
	defer life.Close()
	extra := []*os.File{sock, mem, faults, life}
	for _, l := range layers {
		extra = append(extra, l.f)
	}
	stdin, err := packRanges(ws, layers)
	if err != nil {
		return 0, err
	}
	cmd := exec.Command(self, pagerArg, v.ID, jail, strconv.Itoa(uid), strconv.Itoa(gid), strconv.Itoa(cluster))
	cmd.Dir, cmd.Env = "/", []string{"GOMAXPROCS=4", "GOMEMLIMIT=16MiB"}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(stdin), logf, logf
	cmd.ExtraFiles = extra
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, UseCgroupFD: true, CgroupFD: int(cg.Fd()),
		Cloneflags: syscall.CLONE_NEWPID | syscall.CLONE_NEWNET | syscall.CLONE_NEWIPC}
	if err := startNoNewPrivs(cmd); err != nil {
		return 0, err
	}
	go cmd.Wait()
	return cmd.Process.Pid, nil
}

func pagerListener(path string, uid, gid int) (*os.File, error) {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	l.SetUnlinkOnClose(false)
	defer l.Close()
	if err := os.Lchown(path, uid, gid); err != nil { // mode 0755: only the owner may connect
		return nil, err
	}
	return l.File()
}

// guestRegion is one mapping of guest memory, as Firecracker sends it with the userfaultfd.
type guestRegion struct {
	Base   uint64 `json:"base_host_virt_addr"`
	Size   uint64 `json:"size"`
	Offset uint64 `json:"offset"`
}

// runPager is the pager process.
// args: VM ID (so that its cmdline names the VM, see Alive), an empty dir to live in,
// uid, gid, bytes to copy around a fault.
func runPager(args []string) error {
	if len(args) != 5 {
		return errors.New("usage: boatd " + pagerArg + " VM DIR UID GID CLUSTER")
	}
	uid, err1 := strconv.Atoi(args[2])
	gid, err2 := strconv.Atoi(args[3])
	cluster, err3 := strconv.Atoi(args[4])
	if err := errors.Join(err1, err2, err3); err != nil {
		return err
	}
	if err := lockUp(args[1], uid, gid); err != nil {
		return fmt.Errorf("locking up: %w", err)
	}
	return servePager(uid, uint64(cluster))
}

// servePager serves the VMM of uid: fd 3 listens, fd 4 is the memory file, fd 5 logs the
// faults, fd 6 is the VMM's pidfd, fds from 7 are the layers, stdin has packRanges.
func servePager(uid int, cluster uint64) error {
	t0 := time.Now()
	const vmmFD = 6
	in, err := io.ReadAll(io.LimitReader(os.Stdin, wsMaxFile))
	if err != nil {
		return err
	}
	lists, err := unpackRanges(in)
	if err != nil {
		return err
	}
	ws := lists[0]
	var layers []*memLayer
	for i, r := range lists[1:] {
		layers = append(layers, &memLayer{os.NewFile(uintptr(pagerFirstLayer+i), "layer"), r})
	}
	mem, err := mapMemFile(os.NewFile(4, memFile))
	if err != nil {
		return err
	}
	src := newMemSource(mem, layers)
	setup := time.Since(t0)
	uffd, regions, err := acceptVMM(3, vmmFD, uid)
	if err != nil || uffd < 0 {
		return err
	}
	p, err := newPager(uffd, regions, src)
	if err != nil {
		return err
	}
	p.log, p.setup, p.settle = os.NewFile(5, pagerLog), setup, pagerSettle
	p.cluster = max(cluster/p.page, 1) * p.page
	return p.serve(vmmFD, ws)
}

// packRanges is what the pager reads from stdin: the working set, then each layer's
// ranges, bottom first. Their files are the fds from pagerFirstLayer.
func packRanges(ws []pageRange, layers []*memLayer) (out []byte, err error) {
	lists := [][]pageRange{ws}
	for _, l := range layers {
		lists = append(lists, l.ranges)
	}
	for _, l := range lists {
		out = binary.NativeEndian.AppendUint64(out, uint64(len(l)))
		if out, err = binary.Append(out, binary.NativeEndian, l); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func unpackRanges(b []byte) (lists [][]pageRange, err error) {
	const size = 16
	for len(b) > 0 {
		if len(b) < 8 || binary.NativeEndian.Uint64(b) > uint64(len(b)-8)/size {
			return nil, errors.New("truncated ranges")
		}
		l := make([]pageRange, binary.NativeEndian.Uint64(b))
		n, err := binary.Decode(b[8:], binary.NativeEndian, l)
		if err != nil {
			return nil, err
		}
		lists, b = append(lists, l), b[8+n:]
	}
	if len(lists) == 0 {
		return nil, errors.New("no working set")
	}
	return lists, nil
}

// memSource is the memory file, and for each page the topmost layer that gave it: the
// same bytes, but in the page cache already.
type memSource struct {
	files [][]byte // the memory file, then the layers
	from  []uint8  // by page: index into files
	page  uint64
}

func newMemSource(mem []byte, layers []*memLayer) *memSource {
	page := uint64(os.Getpagesize())
	s := &memSource{files: [][]byte{mem}, from: make([]uint8, (uint64(len(mem))+page-1)/page), page: page}
	if err := s.addLayers(layers); err != nil {
		log.Printf("memory layers: %v", err)
		clear(s.from)
	}
	return s
}

func (s *memSource) addLayers(layers []*memLayer) error {
	if len(layers) > 255 {
		return fmt.Errorf("%d layers", len(layers))
	}
	page := int64(s.page)
	for i, l := range layers {
		f, err := mapMemFile(l.f)
		if err != nil {
			return err
		}
		s.files = append(s.files, f)
		size := int64(min(len(f), len(s.files[0])))
		for _, r := range l.ranges {
			if r[0] < 0 || r[1] <= 0 || (r[0]|r[1])%page != 0 || r[0] > size || r[1] > size-r[0] {
				return fmt.Errorf("range %v of a file of %d bytes", r, size)
			}
			for p := r[0] / page; p < (r[0]+r[1])/page; p++ {
				s.from[p] = uint8(i + 1)
			}
		}
	}
	return nil
}

// run is the start of [off, off+length) that lies in one file.
func (s *memSource) run(off, length uint64) []byte {
	n, end, from := s.page, length, s.from[off/s.page]
	for n < end && s.from[(off+n)/s.page] == from {
		n += s.page
	}
	return s.files[from][off:][:min(n, end)]
}

func mapMemFile(f *os.File) ([]byte, error) {
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	return syscall.Mmap(int(f.Fd()), 0, int(st.Size()), syscall.PROT_READ, syscall.MAP_PRIVATE)
}

// acceptVMM takes the userfaultfd and the memory layout from the VMM. fd -1: it exited.
func acceptVMM(listener, vmmFD, uid int) (int, []guestRegion, error) {
	if gone, err := waitReadable(listener, vmmFD); gone || err != nil {
		return -1, nil, err
	}
	conn, _, err := syscall.Accept4(listener, syscall.SOCK_CLOEXEC)
	if err != nil {
		return -1, nil, err
	}
	defer syscall.Close(conn)
	syscall.Close(listener)
	if cred, err := syscall.GetsockoptUcred(conn, syscall.SOL_SOCKET, syscall.SO_PEERCRED); err != nil || int(cred.Uid) != uid {
		return -1, nil, fmt.Errorf("a stranger connected: %+v, %v", cred, err)
	}
	if gone, err := waitReadable(conn, vmmFD); gone || err != nil {
		return -1, nil, err
	}
	msg, oob := make([]byte, pagerMaxMsg), make([]byte, syscall.CmsgSpace(4))
	n, on, _, _, err := syscall.Recvmsg(conn, msg, oob, syscall.MSG_CMSG_CLOEXEC)
	if err != nil {
		return -1, nil, err
	}
	var regions []guestRegion
	if err := json.Unmarshal(msg[:n], &regions); err != nil {
		return -1, nil, fmt.Errorf("memory layout: %w", err)
	}
	ctl, err := syscall.ParseSocketControlMessage(oob[:on])
	if err != nil || len(ctl) != 1 {
		return -1, nil, fmt.Errorf("no userfaultfd: %v", err)
	}
	fds, err := syscall.ParseUnixRights(&ctl[0])
	if err != nil || len(fds) != 1 {
		return -1, nil, fmt.Errorf("no userfaultfd: %v", err)
	}
	return fds[0], regions, syscall.SetNonblock(fds[0], true)
}

// waitReadable waits for fd to be readable, or reports that the VMM is gone.
func waitReadable(fd, vmmFD int) (gone bool, err error) {
	type pollFD struct {
		fd              int32
		events, revents int16
	}
	for {
		fds := [2]pollFD{{fd: int32(vmmFD), events: pollIn}, {fd: int32(fd), events: pollIn}}
		_, _, e := syscall.Syscall6(syscall.SYS_PPOLL, uintptr(unsafe.Pointer(&fds[0])), 2, 0, 0, 0, 0)
		switch {
		case e == syscall.EINTR:
		case e != 0:
			return false, e
		case fds[0].revents != 0:
			return true, nil
		case fds[1].revents != 0:
			return false, nil
		}
	}
}

// pager serves one VM's faults with pagerWorkers goroutines while pagerCopiers copy the
// working set. mu, which the copies share, makes "was this page given back?" and the copy
// after it one step, against the reading of the event that says so: until that is read,
// the kernel refuses the copy (EAGAIN). Nothing reads the disk with mu held.
type pager struct {
	uffd    int
	regions []guestRegion
	mem     *memSource
	page    uint64
	cluster uint64      // copied around a fault
	die     func(error) // the guest cannot go on
	log     io.Writer
	logged  int
	served  atomic.Int64
	protect uint64        // the copy mode of the pages around a fault, see keepClean
	free    int64         // faults until then
	setup   time.Duration // until it could take the VMM's call
	settle  time.Duration // from the working set to giveBack; 0: never
	source  sync.RWMutex  // over mem; written with TryLock only: a waiting writer would stop serve, which its readers wait for

	patience time.Duration                                           // with a kernel that has no memory for a page
	fake     func(op uintptr, arg [5]uint64) (uint64, syscall.Errno) // tests: instead of the ioctl

	mu      sync.RWMutex
	removed []uint64 // bitmap over mem: pages that read as zeros now
	buf     []byte
}

func newPager(uffd int, regions []guestRegion, mem *memSource) (*pager, error) {
	page, size := mem.page, uint64(len(mem.files[0]))
	for _, r := range regions { // from the VMM: never trusted to stay within our file
		if r.Size == 0 || r.Offset > size || r.Size > size-r.Offset || (r.Base|r.Size|r.Offset)%page != 0 || r.Base+r.Size < r.Base {
			return nil, fmt.Errorf("guest region %+v does not fit a memory file of %d bytes", r, size)
		}
	}
	if len(regions) == 0 {
		return nil, errors.New("no guest regions")
	}
	return &pager{patience: pagerPatience, uffd: uffd, regions: regions, mem: mem, page: page, cluster: pagerCluster, free: pagerFree, die: func(err error) { log.Fatalf("pager: %v", err) },
		removed: make([]uint64, size/page/64+1), buf: make([]byte, 64*uffdMsgLen)}, nil
}

// pageFault is a fault's address and its UFFD_PAGEFAULT_FLAG_*.
type pageFault struct{ addr, flags uint64 }

// keepClean lets later copies be write-protected. KVM maps a page that the guest reads
// writable if the host's mapping is, and then counts it as dirty: the next stop would write
// all that the guest had read (2 GiB: 9 s, not 1). A mapped memory file has no such pages.
//
// But the first write to a protected page costs one more fault, some 50 us, and a start
// writes to much of what it touches. So the working set and the first pagerFree faults are
// copied writable. After that only the page that faulted is: KVM asks for each as if to
// write (its async_pf_execute), so nobody can tell a read. The rest of its cluster is
// protected. A stop then writes wsMaxBytes, pagerFree clusters and a 16th of what else was
// read too much, at most. A kernel without write protection serves on.
func (p *pager) keepClean() {
	for _, r := range p.regions {
		if _, e := p.ioctl(uffdioRegister, r.Base, r.Size, uffdRegisterBoth); e != 0 {
			log.Printf("%s no write protection, stops write more: %v", pagerSays, e)
			return
		}
	}
	p.protect = uffdCopyWP
}

func (p *pager) serve(vmmFD int, ws []pageRange) error {
	p.keepClean()
	queue := make(chan pageFault, pagerQueue)
	for range pagerWorkers {
		go func() {
			for f := range queue {
				p.fault(f, true)
			}
		}()
	}
	go func() {
		p.populate(ws)
		if p.settle > 0 {
			time.Sleep(p.settle)
			p.giveBack()
		}
	}()
	for {
		if gone, err := waitReadable(p.uffd, vmmFD); gone || err != nil {
			log.Printf("%s served %d faults in all", pagerSays, p.served.Load())
			return err
		}
		faults, err := p.drain()
		if err != nil {
			return err
		}
		// Waking a worker costs more than most faults. But only a worker may wait for a
		// remove event to be read: this loop reads them.
		if len(faults) == 1 && len(queue) == 0 && p.fault(faults[0], false) {
			continue
		}
		for _, f := range faults {
			queue <- f
		}
	}
}

func (p *pager) populate(ws []pageRange) {
	t0, bytes := time.Now(), int64(0)
	defer func() {
		log.Printf("%s ready after %d ms, copied %d MiB in %d ms, %d faults meanwhile", pagerSays, p.setup.Milliseconds(), bytes>>20, time.Since(t0).Milliseconds(), p.served.Load())
	}()
	type chunk struct {
		r          guestRegion
		at, length uint64
	}
	chunks := make(chan chunk, 64) // in the order of need
	var copiers sync.WaitGroup
	for range pagerCopiers {
		copiers.Add(1)
		go func() {
			defer copiers.Done()
			for c := range chunks {
				if _, e := p.fill(c.r, c.at, c.length, 0, true, true); e != 0 && !harmless(e) && e != syscall.ENOMEM { // a hint: what the guest needs of it faults
					p.die(fmt.Errorf("working set: %w", e))
				}
			}
		}()
	}
	for _, w := range ws {
		bytes += w[1]
		for _, r := range p.regions {
			lo, hi := max(uint64(w[0]), r.Offset)/p.page*p.page, min(uint64(w[0]+w[1])+p.page-1, r.Offset+r.Size)/p.page*p.page
			for off := lo; off < hi; off += pagerChunk {
				chunks <- chunk{r, off - r.Offset, min(pagerChunk, hi-off)}
			}
		}
	}
	close(chunks)
	copiers.Wait()
}

// giveBack lets go of the layers (the memory file has the same bytes), of the page cache
// that its mapping holds and of the heap. The guest's own pages stay: they are its RAM.
func (p *pager) giveBack() {
	for !p.source.TryLock() {
		time.Sleep(time.Millisecond)
	}
	files := p.mem.files
	p.mem = newMemSource(files[0], nil)
	for _, f := range files[1:] {
		syscall.Munmap(f)
	}
	syscall.Madvise(files[0], syscall.MADV_DONTNEED)
	p.source.Unlock()
	debug.FreeOSMemory()
}

// harmless: the page is there already, or the VMM is exiting or unmapped it.
func harmless(e syscall.Errno) bool {
	return e == syscall.EEXIST || e == syscall.ESRCH || e == syscall.ENOENT
}

// drain reads the queue: it returns the faults and marks what the guest gave back.
func (p *pager) drain() (faults []pageFault, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for {
		n, err := syscall.Read(p.uffd, p.buf)
		if err == syscall.EAGAIN {
			return faults, nil
		} else if err == syscall.EINTR {
			continue
		} else if err != nil || n < uffdMsgLen {
			return nil, fmt.Errorf("reading the userfaultfd: %d bytes, %v", n, err)
		}
		for m := p.buf[:n]; len(m) >= uffdMsgLen; m = m[uffdMsgLen:] {
			a, b := binary.NativeEndian.Uint64(m[8:]), binary.NativeEndian.Uint64(m[16:])
			switch m[0] {
			case uffdEventPagefault: // flags, address
				faults = append(faults, pageFault{b, a})
				if a&uffdFaultWP == 0 { // else the page was there
					p.record(b)
				}
			case uffdEventRemove: // start, end
				p.remove(a, b)
			}
		}
	}
}

// record logs the page of a fault for the next restore.
func (p *pager) record(addr uint64) {
	for _, r := range p.regions {
		if p.log != nil && p.logged < pagerLogs && addr >= r.Base && addr-r.Base < r.Size {
			p.logged++
			p.log.Write(binary.NativeEndian.AppendUint64(nil, (addr-r.Base+r.Offset)/p.page*p.page)) // best effort: a hint
		}
	}
}

func (p *pager) remove(start, end uint64) {
	for _, r := range p.regions {
		for a := max(start, r.Base); a < min(end, r.Base+r.Size); a += p.page {
			i := (a - r.Base + r.Offset) / p.page
			p.removed[i/64] |= 1 << (i % 64)
		}
	}
}

func (p *pager) isRemoved(off uint64) bool {
	i := off / p.page
	return p.removed[i/64]&(1<<(i%64)) != 0
}

// fault serves one fault. false: it has to wait for an unread remove event, and wait is false.
func (p *pager) fault(f pageFault, wait bool) bool {
	e := p.serveFault(f, wait)
	if e == syscall.EAGAIN {
		return false
	}
	p.served.Add(1)
	if e != 0 && !harmless(e) {
		p.die(fmt.Errorf("fault at %#x (flags %d): %w", f.addr, f.flags, e))
	}
	return true
}

func (p *pager) serveFault(f pageFault, wait bool) syscall.Errno {
	for _, r := range p.regions {
		if f.addr < r.Base || f.addr-r.Base >= r.Size {
			continue
		}
		// Forward from the fault to the end of its cluster, or to the first page that is there.
		at := (f.addr - r.Base) / p.page * p.page
		end := min(at/p.cluster*p.cluster+p.cluster, r.Size)
		if f.flags&uffdFaultWP != 0 { // writers go on
			return p.unprotect(r.Base+at, end-at, wait)
		}
		if p.protect != 0 && p.served.Load() >= p.free { // the page itself last: that wakes the guest
			if _, e := p.fill(r, at+p.page, end-at-p.page, p.protect, false, false); e != 0 && e != syscall.EAGAIN && !harmless(e) {
				return e
			}
			end = at + p.page
		}
		n, e := p.fill(r, at, end-at, 0, false, wait)
		switch {
		case n > 0 && (e == syscall.EEXIST || e == syscall.EAGAIN):
			return 0
		case e == syscall.EEXIST: // a copy was faster: its wake may have been too early
			_, e = p.ioctl(uffdioWake, r.Base+at, p.page)
		}
		return e
	}
	return syscall.EFAULT
}

// unprotect lets the guest write to the pages at addr, and wakes it. Pages that are not
// there stay so.
func (p *pager) unprotect(addr, length uint64, wait bool) syscall.Errno {
	var short time.Time
	for {
		_, e := p.ioctl(uffdioUnprotect, addr, length)
		if e == syscall.ENOMEM {
			e = p.noMemory(&short, wait)
		}
		if e != syscall.EAGAIN || !wait {
			return e
		}
		time.Sleep(pagerRetry) // a remove is unread, as in fill
	}
}

// noMemory is the answer to a call for which the kernel had no memory, first at since: to try
// again (EAGAIN), as after an unread remove, until that has lasted for p.patience. Only a
// caller that may wait sleeps here, so serve still sees the VMM's end at once.
func (p *pager) noMemory(since *time.Time, wait bool) syscall.Errno {
	if since.IsZero() {
		*since = time.Now()
	}
	if time.Since(*since) >= p.patience {
		return syscall.ENOMEM
	}
	if wait {
		time.Sleep(time.Millisecond)
	}
	return syscall.EAGAIN
}

// fill gives length bytes at offset at of r their content: the file's, or zeros once the
// guest gave them back. It passes over pages that are there already, or stops at the first.
// While a remove event is unread nothing can be filled: it waits, or returns EAGAIN.
// mode: that of the copies. n: how far it came.
func (p *pager) fill(r guestRegion, at, length, mode uint64, pass, wait bool) (n uint64, e syscall.Errno) {
	p.source.RLock()
	defer p.source.RUnlock()
	var short time.Time // since when there has been no memory for the next page
	for n < length {
		src := p.mem.run(r.Offset+at+n, length-n)
		// Reads the pages from the disk before mu is taken. An error shows again in the copy.
		syscall.Syscall(syscall.SYS_MADVISE, uintptr(unsafe.Pointer(&src[0])), uintptr(len(src)), madvPopulateRead)
		for done := uint64(0); done < uint64(len(src)); {
			got, e := p.tryFill(r, at+n, src[done:], mode)
			done, n = done+got, n+got
			if e == syscall.ENOMEM {
				e = p.noMemory(&short, wait)
			} else {
				short = time.Time{}
			}
			switch {
			case e == syscall.EAGAIN && got == 0 && !wait:
				return n, e
			case e == syscall.EAGAIN && got == 0:
				time.Sleep(pagerRetry) // a remove is unread: serve reads it, and what to fill with is decided anew
			case e == syscall.EEXIST && pass:
				done, n = done+p.page, n+p.page
			case e != 0 && e != syscall.EAGAIN: // EAGAIN after some pages: the next one says why
				return n, e
			}
		}
	}
	return n, 0
}

// tryFill fills the start of src's pages: as many as were all given back, or all were not.
func (p *pager) tryFill(r guestRegion, at uint64, src []byte, mode uint64) (uint64, syscall.Errno) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	n, removed := p.page, p.isRemoved(r.Offset+at)
	for n < uint64(len(src)) && p.isRemoved(r.Offset+at+n) == removed {
		n += p.page
	}
	if removed {
		return p.ioctl(uffdioZeropage, r.Base+at, n)
	}
	return p.ioctl(uffdioCopy, r.Base+at, uint64(uintptr(unsafe.Pointer(&src[0]))), n, mode)
}

// ioctl returns how many bytes a copy or zeropage filled: with EAGAIN maybe some.
func (p *pager) ioctl(op uintptr, fields ...uint64) (uint64, syscall.Errno) {
	var arg [5]uint64 // the longest: struct uffdio_copy
	copy(arg[:], fields)
	if p.fake != nil {
		return p.fake(op, arg)
	}
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(p.uffd), op, uintptr(unsafe.Pointer(&arg[0])))
	filled := int64(arg[3]) // the last field of a zeropage
	if op == uffdioCopy {   // there it is the mode
		filled = int64(arg[4])
	}
	return uint64(max(filled, 0)), e
}
