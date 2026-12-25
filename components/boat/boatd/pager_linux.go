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
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	uffdioCopy     = 0xC028AA03
	uffdioZeropage = 0xC020AA04
	uffdioWake     = 0x8010AA02

	uffdEventPagefault = 0x12
	uffdEventRemove    = 0x15
	uffdMsgLen         = 32

	pagerCluster = 64 << 10  // copied around a fault
	pagerChunk   = 256 << 10 // of the working set per copy: a fault waits for one at most
	pagerRetry   = 50 * time.Microsecond
	// Every fault that waits for the disk holds a thread, and the VM's cgroup has 256
	// (pids.max), while KVM alone may wait for 64 pages per vCPU. The Go runtime aborts
	// when it cannot start a thread. The queue is longer than the faults a VM can have.
	pagerWorkers = 16
	pagerCopiers = 2 // of the working set
	pagerQueue   = 1 << 16

	pagerFirstLayer = 6        // fd
	pagerMaxMsg     = 64 << 10 // Firecracker's description of the guest memory

	pollIn           = 1
	madvPopulateRead = 22
)

// StartPager runs a pager for vmm in the VM's cgroup, as the VM's uid. It inherits the
// listening socket, the memory file and its hot layers, so it opens nothing itself.
func (p realProcs) StartPager(v VM, root string, ws []pageRange, layers []*memLayer, uid, gid, vmm int) (int, error) {
	if !p.cfg.cgroupLimits || p.cfg.CgroupParent == "" {
		return 0, errors.New("needs the VM's cgroup")
	}
	if _, err := os.Stat("/dev/userfaultfd"); err != nil {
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
	in, extra := pagerInput{WS: ws}, []*os.File{sock, mem, faults}
	for _, l := range layers {
		in.Layers, extra = append(in.Layers, l.ranges), append(extra, l.f)
	}
	stdin, err := json.Marshal(in)
	if err != nil {
		return 0, err
	}
	cmd := exec.Command(self, pagerArg, v.ID, strconv.Itoa(vmm), strconv.Itoa(uid))
	cmd.Dir, cmd.Env = "/", []string{"GOMAXPROCS=4", "GOMEMLIMIT=16MiB"}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(stdin), logf, logf
	cmd.ExtraFiles = extra
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, UseCgroupFD: true, CgroupFD: int(cg.Fd()),
		Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)}}
	if err := cmd.Start(); err != nil {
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

// runPager is the pager process: fd 3 listens, fd 4 is the memory file, fd 5 logs the
// faults, fds from 6 are the layers, stdin has a pagerInput (no working set: only record).
// args: VM ID (so that its cmdline names the VM, see Alive), VMM pid, uid.
func runPager(args []string) error {
	if len(args) != 3 {
		return errors.New("usage: boatd " + pagerArg + " VM VMM-PID UID")
	}
	t0 := time.Now()
	vmm, err1 := strconv.Atoi(args[1])
	uid, err2 := strconv.Atoi(args[2])
	if err := errors.Join(err1, err2); err != nil {
		return err
	}
	vmmFD, _, e := syscall.Syscall(sysPidfdOpen, uintptr(vmm), 0, 0)
	if e == syscall.ESRCH {
		return nil // it is gone already
	} else if e != 0 {
		return fmt.Errorf("pidfd_open: %w", e)
	}
	var in pagerInput
	if err := json.NewDecoder(io.LimitReader(os.Stdin, wsMaxFile)).Decode(&in); err != nil {
		return fmt.Errorf("working set: %w", err)
	}
	ws := in.WS
	var layers []*memLayer
	for i, r := range in.Layers {
		layers = append(layers, &memLayer{os.NewFile(uintptr(pagerFirstLayer+i), "layer"), r})
	}
	mem, err := mapMemory(os.NewFile(4, memFile), layers)
	if err != nil {
		return err
	}
	setup := time.Since(t0)
	uffd, regions, err := acceptVMM(3, int(vmmFD), uid)
	if err != nil || uffd < 0 {
		return err
	}
	p, err := newPager(uffd, regions, mem)
	if err != nil {
		return err
	}
	p.log, p.setup = os.NewFile(5, pagerLog), setup
	if len(ws) == 0 {
		p.cluster = p.page
	}
	return p.serve(int(vmmFD), ws)
}

// pagerInput is what boatd tells the pager on stdin.
type pagerInput struct {
	WS     []pageRange   `json:"ws"`
	Layers [][]pageRange `json:"layers,omitempty"` // bottom first; their files are the fds from pagerFirstLayer
}

// mapMemory maps the memory file, with each layer's ranges mapped over it from the layer's
// file: the same bytes, but in the page cache already.
func mapMemory(f *os.File, layers []*memLayer) ([]byte, error) {
	plain, err := syscall.Dup(int(f.Fd()))
	if err != nil {
		return nil, err
	}
	mem, err := mapMemFile(f)
	if err == nil {
		if lerr := mapLayers(mem, layers); lerr != nil {
			log.Printf("memory layers: %v", lerr)
			syscall.Munmap(mem)
			mem, err = mapMemFile(os.NewFile(uintptr(plain), memFile))
			plain = -1
		}
	}
	if plain >= 0 {
		syscall.Close(plain)
	}
	return mem, err
}

func mapLayers(mem []byte, layers []*memLayer) error {
	page := int64(os.Getpagesize())
	for _, l := range layers {
		defer l.f.Close()
		st, err := l.f.Stat()
		if err != nil {
			return err
		}
		size := min(int64(len(mem)), st.Size())
		for _, r := range l.ranges {
			if r[0] < 0 || r[1] <= 0 || (r[0]|r[1])%page != 0 || r[0] > size || r[1] > size-r[0] {
				return fmt.Errorf("range %v of a file of %d bytes", r, size)
			}
			if _, _, e := syscall.Syscall6(syscall.SYS_MMAP, uintptr(unsafe.Pointer(&mem[r[0]])), uintptr(r[1]),
				syscall.PROT_READ, syscall.MAP_PRIVATE|syscall.MAP_FIXED, l.f.Fd(), uintptr(r[0])); e != 0 {
				return fmt.Errorf("mapping %v: %w", r, e)
			}
		}
	}
	return nil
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
	mem     []byte
	page    uint64
	cluster uint64      // copied around a fault
	die     func(error) // the guest cannot go on
	log     io.Writer
	logged  int
	served  atomic.Int64
	setup   time.Duration // until it could take the VMM's call

	mu      sync.RWMutex
	removed []uint64 // bitmap over mem: pages that read as zeros now
	buf     []byte
}

func newPager(uffd int, regions []guestRegion, mem []byte) (*pager, error) {
	page, size := uint64(os.Getpagesize()), uint64(len(mem))
	for _, r := range regions { // from the VMM: never trusted to stay within our file
		if r.Size == 0 || r.Offset > size || r.Size > size-r.Offset || (r.Base|r.Size|r.Offset)%page != 0 || r.Base+r.Size < r.Base {
			return nil, fmt.Errorf("guest region %+v does not fit a memory file of %d bytes", r, size)
		}
	}
	if len(regions) == 0 {
		return nil, errors.New("no guest regions")
	}
	return &pager{uffd: uffd, regions: regions, mem: mem, page: page, cluster: pagerCluster, die: func(err error) { log.Fatalf("pager: %v", err) },
		removed: make([]uint64, size/page/64+1), buf: make([]byte, 64*uffdMsgLen)}, nil
}

func (p *pager) serve(vmmFD int, ws []pageRange) error {
	queue := make(chan uint64, pagerQueue)
	for range pagerWorkers {
		go func() {
			for addr := range queue {
				p.fault(addr)
			}
		}()
	}
	go p.populate(ws)
	for {
		if gone, err := waitReadable(p.uffd, vmmFD); gone || err != nil {
			return err
		}
		faults, err := p.drain()
		if err != nil {
			return err
		}
		for _, addr := range faults {
			queue <- addr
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
				p.populateChunk(c.r, c.at, c.length)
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

func (p *pager) populateChunk(r guestRegion, at, length uint64) {
	e := p.fill(r, at, length)
	if e == syscall.EEXIST { // a fault was faster for some of it
		for end := at + length; at < end && length > p.page; at += p.page {
			p.populateChunk(r, at, p.page)
		}
		return
	}
	if e != 0 && !harmless(e) {
		p.die(fmt.Errorf("working set: %w", e))
	}
}

// harmless: the page is there already, or the VMM is exiting or unmapped it.
func harmless(e syscall.Errno) bool {
	return e == syscall.EEXIST || e == syscall.ESRCH || e == syscall.ENOENT
}

// drain reads the queue: it returns the faults and marks what the guest gave back.
func (p *pager) drain() (faults []uint64, err error) {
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
				faults = append(faults, b)
				p.record(b)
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

func (p *pager) anyRemoved(off, length uint64) bool {
	for i := off / p.page; i < (off+length)/p.page; i++ {
		if p.removed[i/64]&(1<<(i%64)) != 0 {
			return true
		}
	}
	return false
}

func (p *pager) fault(addr uint64) {
	p.served.Add(1)
	if e := p.serveFault(addr); e != 0 && !harmless(e) {
		p.die(fmt.Errorf("fault at %#x: %w", addr, e))
	}
}

func (p *pager) serveFault(addr uint64) syscall.Errno {
	for _, r := range p.regions {
		if addr < r.Base || addr-r.Base >= r.Size {
			continue
		}
		at := (addr - r.Base) / p.cluster * p.cluster
		if p.fill(r, at, min(p.cluster, r.Size-at)) == 0 {
			return 0
		}
		at = (addr - r.Base) / p.page * p.page // some neighbour is there already
		if e := p.fill(r, at, p.page); e != syscall.EEXIST {
			return e
		}
		return p.ioctl(uffdioWake, r.Base+at, p.page)
	}
	return syscall.EFAULT
}

// fill gives length bytes at offset at of r their content: the file's, or zeros once the
// guest gave them back.
func (p *pager) fill(r guestRegion, at, length uint64) syscall.Errno {
	src := p.mem[r.Offset+at:][:length]
	// Reads the pages from the disk before mu is taken. An error shows again in the copy.
	syscall.Syscall(syscall.SYS_MADVISE, uintptr(unsafe.Pointer(&src[0])), uintptr(length), madvPopulateRead)
	for {
		e := p.tryFill(r, at, length, src)
		if e != syscall.EAGAIN {
			return e
		}
		time.Sleep(pagerRetry) // a remove is unread: serve reads it, and what to fill with is decided anew
	}
}

func (p *pager) tryFill(r guestRegion, at, length uint64, src []byte) syscall.Errno {
	p.mu.RLock()
	defer p.mu.RUnlock()
	switch {
	case !p.anyRemoved(r.Offset+at, length):
		return p.ioctl(uffdioCopy, r.Base+at, uint64(uintptr(unsafe.Pointer(&src[0]))), length)
	case length > p.page:
		return syscall.EEXIST // page by page
	}
	return p.ioctl(uffdioZeropage, r.Base+at, length)
}

func (p *pager) ioctl(op uintptr, fields ...uint64) syscall.Errno {
	var arg [5]uint64 // the longest: struct uffdio_copy
	copy(arg[:], fields)
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(p.uffd), op, uintptr(unsafe.Pointer(&arg[0])))
	return e
}
