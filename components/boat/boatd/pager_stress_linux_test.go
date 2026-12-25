package main

import (
	"encoding/json"
	"math/rand"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"unsafe"
)

// TestPagerProcess is not a test: TestPagerUnderLoad runs it as the pager process.
func TestPagerProcess(t *testing.T) {
	args := os.Getenv("BOAT_TEST_PAGER")
	if args == "" {
		t.Skip("run by TestPagerUnderLoad")
	}
	if err := runPager(strings.Fields(args)); err != nil {
		t.Fatal(err)
	}
}

// Many vCPUs fault while the working set is copied and the balloon gives pages back.
func TestPagerUnderLoad(t *testing.T) {
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(24)) // a faulting reader holds a P
	const pages, page, readers = 1 << 14, 4096, 8
	if os.Getpagesize() != page {
		t.Skip("4 KiB pages only")
	}
	file := filepath.Join(t.TempDir(), "mem")
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	content := make([]byte, pages*page)
	for i := 0; i < pages; i++ {
		*(*uint64)(unsafe.Pointer(&content[i*page])) = uint64(i) + 1
	}
	if _, err := f.Write(content); err != nil {
		t.Fatal(err)
	}
	guest, uffd := guestMemory(t, len(content))
	sock := filepath.Join(t.TempDir(), "s")
	lf, err := pagerListener(sock, os.Getuid(), os.Getgid())
	if err != nil {
		t.Fatal(err)
	}
	faults, err := os.Create(filepath.Join(t.TempDir(), "faults"))
	if err != nil {
		t.Fatal(err)
	}
	vmm := exec.Command("sleep", "600")
	if err := vmm.Start(); err != nil {
		t.Fatal(err)
	}
	defer vmm.Process.Kill()
	var ws []pageRange
	for i := 0; i < pages/2; i++ {
		ws = append(ws, pageRange{int64(rand.Intn(pages)) * page, int64(1+rand.Intn(40)) * page})
	}
	stdin, _ := json.Marshal(pagerInput{WS: firstPages(ws, 32<<20)})
	var out strings.Builder
	pager := exec.Command(os.Args[0], "-test.run=^TestPagerProcess$", "-test.v")
	pager.Env = []string{"BOAT_TEST_PAGER=vm-a " + strconv.Itoa(vmm.Process.Pid) + " " + strconv.Itoa(os.Getuid()), "GOMAXPROCS=2", "GOMEMLIMIT=16MiB"}
	pager.Stdin, pager.Stdout, pager.Stderr = strings.NewReader(string(stdin)), &out, &out
	pager.ExtraFiles = []*os.File{lf, f, faults}
	if err := pager.Start(); err != nil {
		t.Fatal(err)
	}
	var killed atomic.Bool
	ended := make(chan error, 1)
	go func() {
		ended <- pager.Wait()
		if !killed.Load() {
			println("the pager ended early:", out.String()) // the readers hang now: say why
			os.Exit(1)
		}
	}()
	c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: sock, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	layout, _ := json.Marshal([]guestRegion{{uint64(uintptr(unsafe.Pointer(&guest[0]))), uint64(len(content)), 0}})
	if _, _, err := c.WriteMsgUnix(layout, syscall.UnixRights(uffd), nil); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for r := 0; r < readers; r++ {
		wg.Add(1)
		go func(rnd *rand.Rand) {
			defer wg.Done()
			for n := 0; n < 20000; n++ {
				i := rnd.Intn(pages)
				if n%200 == 0 { // the upper half belongs to the balloon
					i = pages/2 + rnd.Intn(pages/2-64)
					if err := syscall.Madvise(guest[i*page:(i+1+rnd.Intn(64))*page], syscall.MADV_DONTNEED); err != nil {
						t.Error(err)
						return
					}
					continue
				}
				got := *(*uint64)(unsafe.Pointer(&guest[i*page]))
				if got != uint64(i)+1 && !(got == 0 && i >= pages/2) {
					t.Errorf("page %d reads %d", i, got)
					return
				}
			}
		}(rand.New(rand.NewSource(int64(r))))
	}
	wg.Wait()
	killed.Store(true)
	vmm.Process.Kill()
	vmm.Wait()
	if err := <-ended; err != nil {
		t.Fatalf("pager: %v\n%s", err, out.String())
	}
}
