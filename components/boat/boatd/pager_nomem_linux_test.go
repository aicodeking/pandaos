package main

import (
	"encoding/binary"
	"errors"
	"os"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// shortPager serves a guest of 64 pages whose kernel has no memory for the first `fails`
// copies. The guest's faults and the VMM's life are pipes.
type shortPager struct {
	*pager
	fails, tries, filled atomic.Int64
	died                 chan error
	uffd, vmm            [2]int
}

const nomemBase = 1 << 30

func newShortPager(t *testing.T, fails int64) *shortPager {
	t.Helper()
	page := uint64(os.Getpagesize())
	s := &shortPager{died: make(chan error, 100)}
	s.fails.Store(fails)
	for _, p := range []*[2]int{&s.uffd, &s.vmm} {
		if err := syscall.Pipe2(p[:], syscall.O_NONBLOCK|syscall.O_CLOEXEC); err != nil {
			t.Fatal(err)
		}
	}
	p, err := newPager(s.uffd[0], []guestRegion{{nomemBase, 64 * page, 0}}, newMemSource(make([]byte, 64*page), nil))
	if err != nil {
		t.Fatal(err)
	}
	p.die = func(err error) { s.died <- err }
	p.fake = func(op uintptr, arg [5]uint64) (uint64, syscall.Errno) {
		if op != uffdioCopy {
			return 0, 0
		}
		if s.tries.Add(1) <= s.fails.Load() {
			return 0, syscall.ENOMEM
		}
		s.filled.Add(int64(arg[2] / page))
		return arg[2], 0
	}
	s.pager = p
	return s
}

func (s *shortPager) guestFaults(t *testing.T, addr uint64) {
	t.Helper()
	msg := make([]byte, uffdMsgLen)
	msg[0] = uffdEventPagefault
	binary.NativeEndian.PutUint64(msg[16:], addr)
	if _, err := syscall.Write(s.uffd[1], msg); err != nil {
		t.Fatal(err)
	}
}

func (s *shortPager) mustLive(t *testing.T) {
	t.Helper()
	select {
	case err := <-s.died:
		t.Fatalf("the pager died: %v", err)
	default:
	}
}

// A host that is out of memory for a moment must not cost a VM its programs.
func TestPagerOutlivesABriefLackOfMemory(t *testing.T) {
	s := newShortPager(t, 5)
	ended := make(chan error, 1)
	go func() { ended <- s.serve(s.vmm[0], []pageRange{{0, 16 * int64(os.Getpagesize())}}) }()
	s.guestFaults(t, nomemBase+32*uint64(os.Getpagesize()))
	eventually(t, "the working set and the fault", func() bool { s.mustLive(t); return s.filled.Load() >= 17 })
	syscall.Close(s.vmm[1])
	if err := <-ended; err != nil {
		t.Fatal(err)
	}
	s.mustLive(t)
}

func TestPagerEndsWithItsVMMWhileMemoryIsShort(t *testing.T) {
	s := newShortPager(t, 1<<60)
	s.patience = time.Hour
	ended := make(chan error, 1)
	go func() { ended <- s.serve(s.vmm[0], nil) }()
	s.guestFaults(t, nomemBase)
	eventually(t, "a few tries", func() bool { s.mustLive(t); return s.tries.Load() > 3 })
	syscall.Close(s.vmm[1])
	select {
	case err := <-ended:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("it did not end with its VMM")
	}
	s.mustLive(t)
	s.fails.Store(0) // lets the worker go
}

func TestPagerGivesUpWithoutMemory(t *testing.T) {
	s := newShortPager(t, 1<<60)
	s.patience = 20 * time.Millisecond
	s.fault(pageFault{nomemBase, 0}, true)
	select {
	case err := <-s.died:
		if !errors.Is(err, syscall.ENOMEM) || s.tries.Load() < 2 {
			t.Fatalf("%v after %d tries", err, s.tries.Load())
		}
	default:
		t.Fatal("a fault went unserved and the pager lives on")
	}
}

// The working set is a hint: a page of it that finds no memory may still come by a fault.
func TestPagerDropsAHintWithoutMemory(t *testing.T) {
	s := newShortPager(t, 1<<60)
	s.patience = 0
	page := int64(os.Getpagesize())
	s.populate([]pageRange{{0, page}, {8 * page, page}})
	s.mustLive(t)
	if n := s.tries.Load(); n != 2 {
		t.Fatalf("%d tries, want both hints", n)
	}
	s.fault(pageFault{nomemBase, 0}, true) // a guest waits for this one
	select {
	case <-s.died:
	default:
		t.Fatal("a fault went unserved and the pager lives on")
	}
}
