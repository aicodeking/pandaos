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
	"syscall"
	"unsafe"
)

const (
	uffdioCopy     = 0xC028AA03
	uffdioZeropage = 0xC020AA04
	uffdioWake     = 0x8010AA02

	uffdEventPagefault = 0x12
	uffdEventRemove    = 0x15
	uffdMsgLen         = 32

	pagerCluster = 64 << 10 // copied around a fault
	pagerChunk   = 1 << 20  // of the working set, between two looks at the queue
	pagerMaxMsg  = 64 << 10 // Firecracker's description of the guest memory

	pollIn = 1
)

// StartPager runs a pager for vmm in the VM's cgroup, as the VM's uid. It inherits the
// listening socket and the memory file, so it opens nothing itself.
func (p realProcs) StartPager(v VM, root string, ws []pageRange, uid, gid, vmm int) (int, error) {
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
	logf, err := os.OpenFile(filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(root))), "firecracker.log"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return 0, err
	}
	defer logf.Close()
	ranges, err := json.Marshal(ws)
	if err != nil {
		return 0, err
	}
	cmd := exec.Command(self, pagerArg, v.ID, strconv.Itoa(vmm), strconv.Itoa(uid))
	cmd.Dir, cmd.Env = "/", []string{"GOMAXPROCS=2", "GOMEMLIMIT=16MiB"}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(ranges), logf, logf
	cmd.ExtraFiles = []*os.File{sock, mem}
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

// runPager is the pager process: fd 3 listens, fd 4 is the memory file, stdin has the
// working set. args: VM ID (so that its cmdline names the VM, see Alive), VMM pid, uid.
func runPager(args []string) error {
	if len(args) != 3 {
		return errors.New("usage: boatd " + pagerArg + " VM VMM-PID UID")
	}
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
	var ws []pageRange
	if err := json.NewDecoder(io.LimitReader(os.Stdin, wsMaxFile)).Decode(&ws); err != nil {
		return fmt.Errorf("working set: %w", err)
	}
	mem, err := mapMemFile(os.NewFile(4, memFile))
	if err != nil {
		return err
	}
	uffd, regions, err := acceptVMM(3, int(vmmFD), uid)
	if err != nil || uffd < 0 {
		return err
	}
	p, err := newPager(uffd, regions, mem)
	if err != nil {
		return err
	}
	return p.serve(int(vmmFD), ws)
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

// pager serves one VM's faults. While a remove event (the balloon gave pages back) is
// unread, every copy fails with EAGAIN: the queue is read then, and faults wait in it.
type pager struct {
	uffd    int
	regions []guestRegion
	mem     []byte
	page    uint64
	faults  []uint64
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
	return &pager{uffd: uffd, regions: regions, mem: mem, page: page, removed: make([]uint64, size/page/64+1), buf: make([]byte, 64*uffdMsgLen)}, nil
}

func (p *pager) serve(vmmFD int, ws []pageRange) error {
	for _, r := range p.regions {
		for _, w := range ws {
			lo, hi := max(uint64(w[0]), r.Offset)/p.page*p.page, min(uint64(w[0]+w[1])+p.page-1, r.Offset+r.Size)/p.page*p.page
			for off := lo; off < hi; off += pagerChunk {
				if e := p.fill(r, off-r.Offset, min(pagerChunk, hi-off)); e != 0 && !harmless(e) {
					return fmt.Errorf("working set: %w", e)
				}
				if err := p.answer(); err != nil {
					return err
				}
			}
		}
	}
	for {
		if err := p.answer(); err != nil {
			return err
		}
		if gone, err := waitReadable(p.uffd, vmmFD); gone || err != nil {
			return err
		}
	}
}

// harmless: the page is there already, or the VMM is exiting or unmapped it.
func harmless(e syscall.Errno) bool {
	return e == syscall.EEXIST || e == syscall.ESRCH || e == syscall.ENOENT
}

// answer reads the queue and serves its faults.
func (p *pager) answer() error {
	if err := p.drain(); err != nil {
		return err
	}
	for len(p.faults) > 0 {
		addr := p.faults[0]
		p.faults = p.faults[1:]
		if e := p.fault(addr); e != 0 && !harmless(e) {
			return fmt.Errorf("fault at %#x: %w", addr, e)
		}
	}
	return nil
}

func (p *pager) drain() error {
	for {
		n, err := syscall.Read(p.uffd, p.buf)
		if err == syscall.EAGAIN {
			return nil
		} else if err == syscall.EINTR {
			continue
		} else if err != nil || n < uffdMsgLen {
			return fmt.Errorf("reading the userfaultfd: %d bytes, %v", n, err)
		}
		for m := p.buf[:n]; len(m) >= uffdMsgLen; m = m[uffdMsgLen:] {
			a, b := binary.NativeEndian.Uint64(m[8:]), binary.NativeEndian.Uint64(m[16:])
			switch m[0] {
			case uffdEventPagefault: // flags, address
				p.faults = append(p.faults, b)
			case uffdEventRemove: // start, end
				p.remove(a, b)
			}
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

func (p *pager) fault(addr uint64) syscall.Errno {
	for _, r := range p.regions {
		if addr < r.Base || addr-r.Base >= r.Size {
			continue
		}
		at := (addr - r.Base) / pagerCluster * pagerCluster
		if p.fill(r, at, min(pagerCluster, r.Size-at)) == 0 {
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
// guest gave them back. EAGAIN means a remove is unread: what to fill with is decided anew.
func (p *pager) fill(r guestRegion, at, length uint64) syscall.Errno {
	for {
		if err := p.drain(); err != nil {
			log.Printf("pager: %v", err)
			return syscall.EIO
		}
		var e syscall.Errno
		switch {
		case !p.anyRemoved(r.Offset+at, length):
			e = p.ioctl(uffdioCopy, r.Base+at, uint64(uintptr(unsafe.Pointer(&p.mem[r.Offset+at]))), length)
		case length > p.page:
			return syscall.EEXIST // page by page
		default:
			e = p.ioctl(uffdioZeropage, r.Base+at, length)
		}
		if e != syscall.EAGAIN {
			return e
		}
	}
}

func (p *pager) ioctl(op uintptr, fields ...uint64) syscall.Errno {
	var arg [5]uint64 // the longest: struct uffdio_copy
	copy(arg[:], fields)
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(p.uffd), op, uintptr(unsafe.Pointer(&arg[0])))
	return e
}
