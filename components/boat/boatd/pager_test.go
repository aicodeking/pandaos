package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// pagedVM is a VM resumed with a pager.
func pagedVM(t *testing.T) (*Manager, *fakeHost, VM) {
	t.Helper()
	m, h := newTestManager(t, func(c *Config) { c.UffdRestore = true })
	v := mustCreate(t, m, CreateReq{Team: "t"})
	return m, h, resumed(t, m, v.ID)
}

func resumed(t *testing.T, m *Manager, id string) VM {
	t.Helper()
	if _, err := m.Stop(context.Background(), id, ""); err != nil {
		t.Fatal(err)
	}
	saveWS(m.vmDir(id), []pageRange{{0, 4096}}, nil)
	v, err := m.Start(context.Background(), id, nil)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestPagedRestoreAndFallback(t *testing.T) {
	m, h, v := pagedVM(t)
	if !h.fcOf(t, m, v.ID).called("backend Uffd") || m.pagerOf(v.ID) == 0 {
		t.Fatal("the restore did not use its pager")
	}
	h.failPager = true
	v = resumed(t, m, v.ID)
	if !h.fcOf(t, m, v.ID).called("backend File") || m.pagerOf(v.ID) != 0 {
		t.Fatal("a restore without a pager must map the memory file")
	}
	h.failPager, m.cfg.UffdRestore = false, false
	v = resumed(t, m, v.ID)
	if !h.fcOf(t, m, v.ID).called("backend File") || h.pagerOf(v.PID) != 0 {
		t.Fatal("a pager without uffdRestore")
	}
}

func TestPagerAndVMMEndTogether(t *testing.T) {
	m, h, v := pagedVM(t)
	pager := m.pagerOf(v.ID)
	h.Kill(pager)
	eventually(t, "a VM without its pager to be stopped", func() bool { x, _ := m.get(v.ID); return x.State == Stopped })
	if h.Alive(v.PID, v.ID) {
		t.Fatal("the VMM hangs without its pager")
	}
	v, err := m.Start(context.Background(), v.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	v = resumed(t, m, v.ID)
	pager = m.pagerOf(v.ID)
	if _, err := m.Stop(context.Background(), v.ID, ""); err != nil {
		t.Fatal(err)
	}
	if h.Alive(pager, v.ID) || m.pagerOf(v.ID) != 0 {
		t.Fatal("the pager outlived its VM")
	}
}

func TestPagerAcrossBoatdRestart(t *testing.T) {
	for _, diesMeanwhile := range []bool{false, true} {
		m, h, v := pagedVM(t)
		m.closeWatches()
		pager := m.pagerOf(v.ID)
		if diesMeanwhile {
			h.Kill(pager)
		}
		m2, err := newManager(m.cfg, h.run, h)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(m2.closeWatches)
		x, _ := m2.get(v.ID)
		if diesMeanwhile {
			if x.State != Stopped || h.Alive(v.PID, v.ID) {
				t.Fatalf("a VM without a pager was adopted: %+v", x)
			}
			continue
		}
		if x.State != Running || x.PID != v.PID {
			t.Fatalf("not adopted: %+v", x)
		}
		h.Kill(pager)
		eventually(t, "the adopted VM to stop with its pager", func() bool { x, _ := m2.get(v.ID); return x.State == Stopped })
	}
}

// A VM that an older boatd suspended resumes under this one. That boatd had no pager,
// recorded no load, no host boot and no need_identity.
func TestSuspendedByAnOlderBoatd(t *testing.T) {
	m, h := newTestManager(t, func(c *Config) { c.UffdRestore = false })
	ctx, v := context.Background(), mustCreate(t, m, CreateReq{Team: "t"})
	putKeep(t, m, v.ID)
	if _, err := m.Stop(ctx, v.ID, ""); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the snapshot to be durable", func() bool { return onDisk(t, m, v.ID).SnapSynced })
	m.closeWatches()
	rec, err := os.ReadFile(filepath.Join(m.vmDir(v.ID), "vm.json"))
	if err != nil || strings.Contains(string(rec), "need_identity") {
		t.Fatalf("%v %s", err, rec)
	}
	for _, f := range []string{filepath.Join(m.vmDir(v.ID), loadMark), filepath.Join(m.vmDir(v.ID), wsFile), filepath.Join(m.cfg.StateDir, hostBoot)} {
		os.Remove(f)
	}
	cfg := m.cfg
	cfg.UffdRestore = defaultConfig().UffdRestore
	m2, err := newManager(cfg, h.run, h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m2.closeWatches)
	v, err = m2.Start(ctx, v.ID, nil)
	if err != nil || !v.AgentReady || v.Error != "" {
		t.Fatalf("start: %+v %v", v, err)
	}
	// That boatd recorded no working set, so the memory file is mapped (startPager).
	if fc := h.fcOf(t, m2, v.ID); !fc.called("PUT /snapshot/load") || !fc.called("backend File") {
		t.Fatal("it did not resume from its memory")
	}
	keepsData(t, m2, v.ID)
}

// A pager that dies before the guest answered takes its VMM with it. That guest did
// nothing yet, so the memory is loaded once more, by a new VMM from the memory file: the
// pager may die again (resume_backend_test.go).
func TestPagerThatDiesDuringTheLoad(t *testing.T) {
	m, h, id := pagedStopped(t)
	h.nextLoads(func(f *fakeFC) {
		h.Kill(h.pagerOf(f.pid))
		<-f.done
	})
	v, err := m.Start(context.Background(), id, nil)
	if err != nil || !v.AgentReady || v.Error != "" {
		t.Fatalf("start: %+v %v", v, err)
	}
	if loads, boots := h.loads(id); loads != 2 || boots != 1 || len(h.pagerRuns) != 1 {
		t.Fatalf("%d loads, %d boots, %d pagers", loads, boots, len(h.pagerRuns))
	}
	if !h.fcOf(t, m, id).called("backend File") {
		t.Fatal("the second load used a pager")
	}
	keepsData(t, m, id)
	noLeaks(t, m, h)
}

func TestUffdRestoreConfig(t *testing.T) {
	c := defaultConfig()
	if err := c.validate(); err != nil {
		t.Fatal(err)
	}
	c.HugePages, c.Balloon, c.DiffSnapshots, c.WarmPool = true, false, false, false
	if c.validate() == nil {
		t.Fatal("uffdRestore accepted with hugePages")
	}
	// Untrusted: the pager, but no warm VM or spare, which would exist before its tenant.
	u := untrustedConfig(t)
	if err := u.validate(); err != nil || !u.UffdRestore || u.WarmPool || u.WarmSpares != 0 {
		t.Fatalf("uffdRestore %t warmPool %t warmSpares %d: %v", u.UffdRestore, u.WarmPool, u.WarmSpares, err)
	}
	u.WarmSpares = 1
	if u.validate() == nil {
		t.Fatal("warmSpares accepted with untrustedTenants")
	}
	u.WarmPool = true
	if u.validate() == nil {
		t.Fatal("warmPool and warmSpares accepted with untrustedTenants")
	}
}

// Nothing that a pager is given comes from another team, whatever order they stop in:
// not a page of memory, not a layer, not which pages were needed.
func TestPagersShareNothingAcrossTeams(t *testing.T) {
	m, h := newTestManager(t, func(c *Config) { c.UffdRestore, c.UntrustedTenants = true, true })
	ctx, teams := context.Background(), []string{"a", "b"}
	vms := map[string]string{}
	for _, team := range teams {
		vms[team] = mustCreate(t, m, CreateReq{Team: team}).ID
	}
	const own = 1 << 20 // team a's working set is in the first MiB, b's in the second
	for range 3 {
		for i, team := range teams {
			h.dumpPad = bytes.Repeat([]byte(team), hotUnit-len("mem"))
			if _, err := m.Stop(ctx, vms[team], ""); err != nil {
				t.Fatal(err)
			}
			saveWS(m.vmDir(vms[team]), []pageRange{{int64(i) * own, 4096}}, nil)
			if _, err := m.Start(ctx, vms[team], nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	h.dumpPad = bytes.Repeat([]byte("a"), hotUnit-len("mem"))
	if _, err := m.Fork(ctx, vms["a"], "", "b", nil); err == nil {
		t.Fatal("team b forked a VM of team a")
	}
	child, err := m.Fork(ctx, vms["a"], "", "a", nil)
	if err != nil {
		t.Fatal(err)
	}
	if last := h.pagerRuns[len(h.pagerRuns)-1]; last.vm != child.ID || len(last.marks) < 3 {
		t.Fatalf("the same-team fork has no pager with layers: %+v", last)
	}
	uids := map[int]string{}
	for _, r := range h.pagerRuns {
		if strings.Trim(string(r.marks), r.team) != "" {
			t.Errorf("a pager of team %s was given memory of %q", r.team, r.marks)
		}
		for _, w := range r.ws {
			if w[0]/own != int64(strings.Index("ab", r.team)) && w[0] >= hotUnit { // below: what the dump wrote
				t.Errorf("a pager of team %s was given the working set %v", r.team, r.ws)
			}
		}
		if vm := uids[r.uid]; m.cfg.Jailer != "" && vm != "" && vm != r.vm {
			t.Errorf("%s and %s share uid %d", vm, r.vm, r.uid)
		}
		uids[r.uid] = r.vm
	}
	h.Kill(m.pagerOf(vms["a"])) // as a hostile guest may: it stops that VM and no other
	eventually(t, "the VM without its pager to stop", func() bool { x, _ := m.get(vms["a"]); return x.State == Stopped })
	for _, id := range []string{vms["b"], child.ID} {
		if x, _ := m.get(id); x.State != Running || !h.Alive(m.pagerOf(id), id) {
			t.Errorf("%s of team %s went down with another VM's pager", id, x.Team)
		}
	}
}

// A VMM can write anything into its log: boatd repeats little of it, and quotes it.
func TestPagerLinesAreBounded(t *testing.T) {
	if got := pagerLines("x\nboatd pager: ready\npager: served 3\n"); !reflect.DeepEqual(got, []string{"ready", "served 3"}) {
		t.Fatalf("%q", got)
	}
	got := pagerLines(strings.Repeat("pager: "+strings.Repeat("A", 5000)+"\n", 100))
	if len(got) != pagerSaid || len(got[0]) > 200 {
		t.Fatalf("%d lines of %d bytes", len(got), len(got[0]))
	}
}

// The first resume of a cold-booted VM has no recorded working set and no hot layers: the
// pager would copy nothing ahead, so the memory file is mapped (the next dump records the
// working set from its page cache, touchedRanges). With a working set the pager starts, and
// its faults join the next working set.
func TestNoPagerWithoutAWorkingSet(t *testing.T) {
	m, h := newTestManager(t, func(c *Config) { c.UffdRestore = true })
	ctx, v := context.Background(), mustCreate(t, m, CreateReq{Team: "t"})
	restart := func(between func()) {
		t.Helper()
		if _, err := m.Stop(ctx, v.ID, ""); err != nil {
			t.Fatal(err)
		}
		between()
		if _, err := m.Start(ctx, v.ID, nil); err != nil {
			t.Fatal(err)
		}
	}
	restart(func() {})
	if len(h.pagerRuns) != 0 || m.pagerOf(v.ID) != 0 || !h.fcOf(t, m, v.ID).called("backend File") {
		t.Fatalf("a restore with nothing to copy ahead got a pager: %+v", h.pagerRuns)
	}
	restart(func() { saveWS(m.vmDir(v.ID), []pageRange{{0, wsPage}}, nil) })
	if len(h.pagerRuns) != 1 || len(h.pagerRuns[0].ws) != 1 || h.pagerRuns[0].cluster != pagerCluster {
		t.Fatalf("pagers: %+v", h.pagerRuns)
	}
	const at = 5<<20 + 3*wsPage
	if err := os.WriteFile(filepath.Join(m.vmDir(v.ID), pagerLog), binary.NativeEndian.AppendUint64(nil, at), 0o600); err != nil {
		t.Fatal(err)
	}
	restart(func() {
		if got, want := readWS(m.vmDir(v.ID)).Need, []pageRange{{at, wsPage}, {0, wsPage}}; !reflect.DeepEqual(got, want) {
			t.Fatalf("working set %v, want %v", got, want)
		}
	})
}

func TestPagerFaultsJoinTheWorkingSet(t *testing.T) {
	m, _, v := pagedVM(t)
	var b []byte
	for _, off := range []uint64{8 << 20, 5 << 20} {
		b = binary.NativeEndian.AppendUint64(b, off)
	}
	if err := os.WriteFile(filepath.Join(m.vmDir(v.ID), pagerLog), append(b, 1, 2), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Stop(context.Background(), v.ID, ""); err != nil {
		t.Fatal(err)
	}
	want := []pageRange{{8 << 20, wsPage}, {5 << 20, wsPage}, {0, wsPage}}
	if got := readWS(m.vmDir(v.ID)).Need; !reflect.DeepEqual(got, want) {
		t.Fatalf("working set %v, want %v", got, want)
	}
}

// A full working set still takes what this run needed and it lacked; its oldest end goes.
func TestNewFaultsEnterAFullWorkingSet(t *testing.T) {
	m, _, v := pagedVM(t)
	saveWS(m.vmDir(v.ID), []pageRange{{0, wsMaxBytes}}, nil)
	const at = 2 * wsMaxBytes
	if err := os.WriteFile(filepath.Join(m.vmDir(v.ID), pagerLog), binary.NativeEndian.AppendUint64(nil, at), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Stop(context.Background(), v.ID, ""); err != nil {
		t.Fatal(err)
	}
	want := []pageRange{{at, wsPage}, {0, wsMaxBytes - wsPage}}
	if got := loadWS(m.vmDir(v.ID)); !reflect.DeepEqual(got, want) {
		t.Fatalf("working set %v, want %v", got, want)
	}
}
