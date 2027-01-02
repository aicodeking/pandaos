package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math/rand"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

var sysUserfaultfd = map[string]uintptr{"amd64": 323, "arm64": 282}[runtime.GOARCH]

// guestMemory is anonymous memory whose faults go to a userfaultfd, as Firecracker sets it up.
func guestMemory(t *testing.T, size int) ([]byte, int) {
	t.Helper()
	const userModeOnly, apiVersion, eventRemove = 1, 0xAA, 1 << 3
	fd, _, e := syscall.Syscall(sysUserfaultfd, syscall.O_CLOEXEC|syscall.O_NONBLOCK|userModeOnly, 0, 0)
	if e != 0 {
		t.Skipf("userfaultfd: %v", e)
	}
	api := [3]uint64{apiVersion, eventRemove, 0}
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, 0xC018AA3F, uintptr(unsafe.Pointer(&api[0]))); e != 0 {
		t.Skipf("UFFDIO_API with remove events: %v", e)
	}
	mem, err := syscall.Mmap(-1, 0, size, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_PRIVATE|syscall.MAP_ANON)
	if err != nil {
		t.Fatal(err)
	}
	reg := [4]uint64{uint64(uintptr(unsafe.Pointer(&mem[0]))), uint64(size), 1, 0} // missing pages
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, 0xC020AA00, uintptr(unsafe.Pointer(&reg[0]))); e != 0 {
		t.Fatalf("UFFDIO_REGISTER: %v", e)
	}
	return mem, int(fd)
}

// writeProtected reads the page's uffd-wp bit from pagemap.
func writeProtected(t *testing.T, at []byte) bool {
	t.Helper()
	f, err := os.Open("/proc/self/pagemap")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var b [8]byte
	if _, err := f.ReadAt(b[:], int64(uintptr(unsafe.Pointer(&at[0])))/int64(os.Getpagesize())*8); err != nil {
		t.Fatal(err)
	}
	return binary.NativeEndian.Uint64(b[:])>>57&1 == 1
}

func TestPagerServesARealGuest(t *testing.T) {
	defer debug.SetGCPercent(debug.SetGCPercent(-1)) // a stopped world would stop the pager while a reader waits for it
	page := os.Getpagesize()
	const pages = 512
	file := filepath.Join(t.TempDir(), "mem")
	want := make([]byte, pages*page)
	for i := range want {
		want[i] = byte(i/page + i)
	}
	if err := os.WriteFile(file, want, 0o600); err != nil {
		t.Fatal(err)
	}
	guest, uffd := guestMemory(t, len(want))
	vmm := exec.Command("sleep", "600") // stands for the VMM's life
	if err := vmm.Start(); err != nil {
		t.Fatal(err)
	}
	defer vmm.Process.Kill()
	vmmFD, _, e := syscall.Syscall(sysPidfdOpen, uintptr(vmm.Process.Pid), 0, 0)
	if e != 0 {
		t.Skipf("pidfd_open: %v", e)
	}

	// The VMM's side of the handshake: two regions, the upper half of the file first.
	sock := filepath.Join(t.TempDir(), "s")
	lf, err := pagerListener(sock, os.Getuid(), os.Getgid())
	if err != nil {
		t.Fatal(err)
	}
	c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: sock, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	base, half := uint64(uintptr(unsafe.Pointer(&guest[0]))), uint64(len(want)/2)
	layout, _ := json.Marshal([]guestRegion{{base, half, half}, {base + half, half, 0}})
	if _, _, err := c.WriteMsgUnix(layout, syscall.UnixRights(uffd), nil); err != nil {
		t.Fatal(err)
	}
	defer lf.Close()
	listener, err := syscall.Dup(int(lf.Fd())) // acceptVMM closes it: lf's finalizer would close whoever has that number then
	if err != nil {
		t.Fatal(err)
	}
	got, regions, err := acceptVMM(listener, int(vmmFD), os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	mem, err := mapMemFile(f)
	if err != nil {
		t.Fatal(err)
	}
	p, err := newPager(got, regions, newMemSource(mem, nil))
	if err != nil {
		t.Fatal(err)
	}
	var faulted bytes.Buffer
	p.log, p.die, p.free = &faulted, func(err error) { t.Error(err) }, 1
	ended := make(chan error, 1)
	go func() { ended <- p.serve(int(vmmFD), []pageRange{{int64(3 * page), int64(40 * page)}, {0, 1}}) }()

	at := func(file int) int { return (file + int(half)) % len(want) } // file offset -> guest offset
	for _, i := range []int{511, 3, 256, 0, 100, 101, 255, 42, 43} {
		if o := i * page; !bytes.Equal(guest[at(o):at(o)+page], want[o:o+page]) {
			t.Fatalf("page %d differs", i)
		}
	}
	// What came along with a fault stays protected, so that KVM does not count it as dirty
	// when the guest reads it; a write lifts that.
	for i, want := range map[int]bool{3: false, 100: false, 101: true} { // working set, fault, around it
		if writeProtected(t, guest[at(i*page):]) != want {
			t.Fatalf("page %d: write-protected %t", i, !want)
		}
	}
	o := at(101 * page)
	if guest[o] = want[101*page]; writeProtected(t, guest[o:]) || !bytes.Equal(guest[o:o+page], want[101*page:102*page]) {
		t.Fatal("a write to a protected page")
	}
	p.giveBack() // the pages not asked for yet still come
	// The balloon gives pages back, touched and untouched ones: they read as zeros, their neighbours do not.
	for _, i := range []int{100, 300} {
		if err := syscall.Madvise(guest[at(i*page):at(i*page)+2*page], syscall.MADV_DONTNEED); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < pages; i++ {
		w := want[i*page : (i+1)*page]
		if i == 100 || i == 101 || i == 300 || i == 301 {
			w = make([]byte, page)
		}
		if !bytes.Equal(guest[at(i*page):at(i*page)+page], w) {
			t.Fatalf("page %d differs after the balloon", i)
		}
	}
	vmm.Process.Kill()
	vmm.Wait()
	if err := <-ended; err != nil {
		t.Fatalf("the pager must end with its VMM: %v", err)
	}
	if first := binary.NativeEndian.Uint64(faulted.Bytes()); first != uint64(511*page) {
		t.Fatalf("logged %d as the first fault, want page 511", first)
	}
}

func TestPagerRefusesALayoutOutsideItsFile(t *testing.T) {
	page := uint64(os.Getpagesize())
	mem := newMemSource(make([]byte, 4*page), nil)
	for _, r := range []guestRegion{{page, 5 * page, 0}, {page, page, 4 * page}, {page, page, ^uint64(0) - page + 1}, {page, 0, 0}, {page + 1, page, 0}, {^uint64(0) - page + 1, 2 * page, 0}} {
		if _, err := newPager(-1, []guestRegion{r}, mem); err == nil {
			t.Errorf("accepted %+v", r)
		}
	}
	if _, err := newPager(-1, nil, mem); err == nil {
		t.Error("accepted no region")
	}
	if _, err := newPager(-1, []guestRegion{{page, 2 * page, 2 * page}, {9 * page, 2 * page, 0}}, mem); err != nil {
		t.Error(err)
	}
}

// A kernel without /dev/userfaultfd: the restore maps the memory file (TestPagedRestoreAndFallback).
func TestStartPagerNeedsUserfaultfd(t *testing.T) {
	defer func(d string) { uffdDev = d }(uffdDev)
	uffdDev = filepath.Join(t.TempDir(), "none")
	p := realProcs{Config{cgroupLimits: true, CgroupParent: "boat", Jailer: "/usr/bin/jailer"}}
	if _, err := p.StartPager(VM{ID: "vm-a"}, t.TempDir(), nil, nil, pagerCluster, 1, 1, os.Getpid()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("started without a userfaultfd: %v", err)
	}
}

func TestStartPagerNeedsTheVMsCgroup(t *testing.T) {
	if _, err := (realProcs{}).StartPager(VM{ID: "vm-a"}, t.TempDir(), nil, nil, pagerCluster, 1, 1, os.Getpid()); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Fatalf("started without a cgroup: %v", err)
	}
}

func TestStartPagerNeedsJailer(t *testing.T) {
	p := realProcs{Config{cgroupLimits: true, CgroupParent: "boat"}}
	if _, err := p.StartPager(VM{ID: "vm-a"}, t.TempDir(), nil, nil, pagerCluster, 1, 1, os.Getpid()); err == nil || !strings.Contains(err.Error(), "jailer") {
		t.Fatalf("started without jailer: %v", err)
	}
}

// What the pager copies is the memory file, read from the layers where they have it.
func TestPagerReadsTheLayers(t *testing.T) {
	rnd := rand.New(rand.NewSource(3))
	m, v := hotVM(t, rnd)
	for range 3 {
		mergeRandom(t, m, v, rnd)
	}
	path := filepath.Join(m.root(v.ID), memFile)
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	source := func(spoil func([]*memLayer)) *memSource {
		var ls []*memLayer
		for _, l := range layersOf(m, path) { // the pager closes its own descriptors
			fd, err := syscall.Dup(int(l.f.Fd()))
			if err != nil {
				t.Fatal(err)
			}
			ls = append(ls, &memLayer{os.NewFile(uintptr(fd), "layer"), l.ranges})
		}
		if len(ls) != 4 {
			t.Fatalf("%d layers", len(ls))
		}
		spoil(ls)
		packed, err := packRanges([]pageRange{{1, 2}}, ls)
		if err != nil {
			t.Fatal(err)
		}
		lists, err := unpackRanges(packed)
		if err != nil || len(lists) != 5 || lists[0][0] != (pageRange{1, 2}) {
			t.Fatalf("unpacked %v: %v", lists, err)
		}
		if _, err := unpackRanges(packed[:len(packed)-1]); err == nil {
			t.Fatal("accepted truncated ranges")
		}
		for i, l := range ls {
			l.ranges = lists[i+1]
		}
		return newMemSource(append([]byte(nil), want...), ls)
	}
	read := func(s *memSource) (got []byte, runs int) {
		for off := 0; off < len(want); runs++ {
			b := s.run(uint64(off), uint64(len(want)-off))
			got, off = append(got, b...), off+len(b)
		}
		return got, runs
	}
	s := source(func([]*memLayer) {})
	if got, runs := read(s); !bytes.Equal(got, want) || runs < 20 {
		t.Fatalf("the layers differ from the file, or were not read (%d runs)", runs)
	}
	p := &pager{mem: source(func([]*memLayer) {})}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if p.mem.files[0], err = mapMemFile(f); err != nil { // the kernel cannot read a heap slice again
		t.Fatal(err)
	}
	if p.giveBack(); len(p.mem.files) != 1 {
		t.Fatal("kept the layers")
	}
	if got, _ := read(p.mem); !bytes.Equal(got, want) {
		t.Fatal("the file differs without its layers")
	}
	clear(s.files[0]) // the base covers every page: nothing comes from the file itself
	if got, _ := read(s); !bytes.Equal(got, want) {
		t.Fatal("read the cold file")
	}
	s = source(func(ls []*memLayer) { // a layer that does not fit: the plain file
		ls[2].ranges = []pageRange{{0, int64(len(want)) + int64(os.Getpagesize())}}
	})
	if got, runs := read(s); !bytes.Equal(got, want) || runs != 1 {
		t.Fatalf("no fallback to the file: %d runs", runs)
	}
}
