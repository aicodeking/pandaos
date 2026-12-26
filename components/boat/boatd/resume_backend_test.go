package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// A paged load that fails without a trace is tried once more from the memory file: the
// pager, not the memory, may be what failed (resume.go, bringUp).

// pagedStopped is a stopped VM whose next start uses a pager.
func pagedStopped(t *testing.T) (*Manager, *fakeHost, string) {
	t.Helper()
	m, h, id := stoppedVM(t, func(c *Config) { c.UffdRestore = true })
	saveWS(m.vmDir(id), []pageRange{{0, 4096}}, nil)
	return m, h, id
}

// backends lists the memory backend of each load of id, in no particular order.
func (h *fakeHost) backends(id string) (paged, file int) {
	h.mu.Lock()
	var fcs []*fakeFC
	for _, f := range h.vms {
		if f.id == id {
			fcs = append(fcs, f)
		}
	}
	h.mu.Unlock()
	for _, f := range fcs {
		if f.called("backend Uffd") {
			paged++
		}
		if f.called("backend File") {
			file++
		}
	}
	return paged, file
}

func refuse(*fakeFC) bool { return true }

func TestRefusedPagedLoadFallsBackToTheFile(t *testing.T) {
	m, h, id := pagedStopped(t)
	h.onUffd = refuse
	v, err := m.Start(context.Background(), id, nil)
	if err != nil || v.State != Running || !v.AgentReady || v.Error != "" {
		t.Fatalf("start: %+v %v", v, err)
	}
	if loads, boots := h.loads(id); loads != 2 || boots != 1 { // the boot is the create's
		t.Fatalf("%d loads, %d boots: the guest's memory was lost", loads, boots)
	}
	if paged, file := h.backends(id); paged != 1 || file != 1 {
		t.Fatalf("%d paged and %d file loads, want 1 and 1", paged, file)
	}
	if !h.fcOf(t, m, id).called("backend File") {
		t.Fatal("the VM runs from a paged load")
	}
	keepsData(t, m, id)
	noLeaks(t, m, h)
}

// The client hangs up after the refusal: nothing is loaded again for it, and the memory, which
// the file backend was never asked to load, stays in place for the next start.
func TestRefusedPagedLoadWithoutAClientKeepsTheMemory(t *testing.T) {
	m, h, id := pagedStopped(t)
	ctx, hangUp := context.WithCancel(context.Background())
	defer hangUp()
	var refused atomic.Bool
	h.onUffd = func(*fakeFC) bool { refused.Store(true); return true }
	run := m.run
	m.run = func(stdin, name string, args ...string) error {
		if refused.Load() && strings.Contains(stdin, "netns del") { // endFailed's, before a second try
			hangUp()
		}
		return run(stdin, name, args...)
	}
	if _, err := m.Start(ctx, id, nil); err == nil || !strings.Contains(err.Error(), "intact") {
		t.Fatalf("start: %v", err)
	}
	if loads, boots := h.loads(id); loads != 1 || boots != 1 {
		t.Fatalf("%d loads, %d boots", loads, boots)
	}
	if !hasMemory(m, id) || isKept(m, id) {
		t.Fatal("the memory did not stay in place")
	}
	if v, err := m.Start(context.Background(), id, nil); err != nil || !v.AgentReady {
		t.Fatalf("next start: %+v %v", v, err)
	}
	if loads, boots := h.loads(id); loads != 3 || boots != 1 {
		t.Fatalf("%d loads, %d boots: the guest's memory was lost", loads, boots)
	}
	keepsData(t, m, id)
	noLeaks(t, m, h)
}

func TestPagerThatDiesOnEveryPagedLoad(t *testing.T) {
	m, h, id := pagedStopped(t)
	h.onUffd = func(f *fakeFC) bool { dies(f); return false } // Kill takes the pager along
	v, err := m.Start(context.Background(), id, nil)
	if err != nil || !v.AgentReady || v.Error != "" {
		t.Fatalf("start: %+v %v", v, err)
	}
	if loads, boots := h.loads(id); loads != 2 || boots != 1 {
		t.Fatalf("%d loads, %d boots", loads, boots)
	}
	if paged, file := h.backends(id); paged != 1 || file != 1 {
		t.Fatalf("%d paged and %d file loads, want 1 and 1", paged, file)
	}
	keepsData(t, m, id)
	noLeaks(t, m, h)
}

// takeAgentSock makes the next load's startAgent fail: Firecracker answers 400.
func takeAgentSock(f *fakeFC) { os.WriteFile(filepath.Join(f.root, vsockUDS), nil, 0o600) }

// Both backends refused: the VM boots from its disk, and the memory is set aside, not deleted.
func TestBothBackendsRefusedKeepsTheMemory(t *testing.T) {
	m, h, id := pagedStopped(t)
	h.onUffd = refuse
	h.nextLoads(takeAgentSock)
	v, err := m.Start(context.Background(), id, nil)
	if err != nil || !v.AgentReady {
		t.Fatalf("start: %+v %v", v, err)
	}
	if loads, boots := h.loads(id); loads != 2 || boots != 2 {
		t.Fatalf("%d loads, %d boots", loads, boots)
	}
	if hasMemory(m, id) || !isKept(m, id) {
		t.Fatal("the refused memory was deleted, not set aside")
	}
	keepsData(t, m, id)
	noLeaks(t, m, h)
}

// With hugePages Firecracker cannot load a memory file: a refused load fails the start
// and keeps the memory where it is.
func TestRefusedLoadWithHugePagesKeepsTheMemory(t *testing.T) {
	m, h, id := stoppedVM(t, func(c *Config) { c.UffdRestore = false })
	m.cfg.HugePages, m.cfg.Balloon, m.cfg.DiffSnapshots, m.cfg.WarmPool = true, false, false, false
	h.nextLoads(takeAgentSock)
	if _, err := m.Start(context.Background(), id, nil); err == nil || !strings.Contains(err.Error(), "intact") {
		t.Fatalf("start: %v", err)
	}
	if loads, boots := h.loads(id); loads != 1 || boots != 1 {
		t.Fatalf("%d loads, %d boots", loads, boots)
	}
	if v, _ := m.get(id); v.State != Stopped || !v.HasSnapshot || !hasMemory(m, id) {
		t.Fatalf("the memory is not kept in place: %+v", v)
	}
	noLeaks(t, m, h)
}

// setAside that fails half way puts the pair back and marks it, so that no start loads it
// and no cold boot deletes it.
func TestFailedSetAsideNeitherLoadsNorDeletes(t *testing.T) {
	m, h, id := stoppedVM(t, func(c *Config) { c.UffdRestore = false })
	m.rename = func(from, to string) error {
		if filepath.Base(from) == memFile && filepath.Base(filepath.Dir(to)) == keptDir {
			return os.ErrPermission
		}
		return os.Rename(from, to)
	}
	if ok, err := m.putAside(id); !ok || err == nil {
		t.Fatalf("putAside: %t %v", ok, err)
	}
	if !hasMemory(m, id) || !m.mayHaveRun(id) {
		t.Fatal("a failed setAside must leave the memory in place and marked")
	}
	if _, err := m.Start(context.Background(), id, nil); err == nil {
		t.Fatal("a start went on with memory it could neither load nor set aside")
	}
	if loads, boots := h.loads(id); loads != 0 || boots != 1 {
		t.Fatalf("%d loads, %d boots", loads, boots)
	}
	if !hasMemory(m, id) {
		t.Fatal("the memory was deleted")
	}
	noLeaks(t, m, h)
	m.rename = nil
	if v, err := m.Start(context.Background(), id, nil); err != nil || !v.AgentReady || !isKept(m, id) {
		t.Fatalf("once setAside works, the start boots from the disk: %+v %v", v, err)
	}
	if loads, _ := h.loads(id); loads != 0 {
		t.Fatalf("%d loads of memory that may have run", loads)
	}
}
