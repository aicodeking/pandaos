package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A create from a warm template that does not come up (coldboot.go).

func diesAfterAWrite(f *fakeFC) {
	os.WriteFile(filepath.Join(f.root, diskFile), []byte(`{"/half":"written"}`), 0o600)
	dies(f)
}

func noRebuild(m *Manager) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.warming[m.cfg.DefaultImage+"@"+m.cfg.DefaultSize] = true
}

// withTemplate has a warm template, and builds no other one when that is gone.
func withTemplate(t *testing.T, mod func(*Config)) (m *Manager, h *fakeHost, warm string) {
	t.Helper()
	m, h = newTestManager(t, mod)
	warmed(t, m)
	saveWS(m.warmDir(m.cfg.DefaultImage, m.cfg.DefaultSize), []pageRange{{0, 4096}}, nil)
	noRebuild(m)
	return m, h, m.warmTemplate(m.cfg.DefaultImage, m.cfg.DefaultSize)
}

// isColdVM: v runs, and booted once from a clean disk of its image after so many loads.
func isColdVM(t *testing.T, m *Manager, h *fakeHost, v VM, wantLoads int) {
	t.Helper()
	if v.State != Running || !v.AgentReady || v.NeedIdentity || v.Error != "" || v.HasSnapshot {
		t.Fatalf("created: %+v", v)
	}
	if loads, boots := h.loads(v.ID); loads != wantLoads || boots != 1 {
		t.Fatalf("%d loads, %d boots, want %d and 1", loads, boots, wantLoads)
	}
	f := h.fcOf(t, m, v.ID)
	if _, ok := f.disk()["/half"]; ok {
		t.Fatal("it runs on the disk of the guest that died")
	}
	if len(f.idents) != 1 || f.env["K"] != "v" {
		t.Fatalf("identity %v, env %v", f.idents, f.env)
	}
	if exists(filepath.Join(m.vmDir(v.ID), loadMark)) || hasMemory(m, v.ID) || exists(filepath.Join(m.vmDir(v.ID), keptDir)) || exists(filepath.Join(m.vmDir(v.ID), wsFile)) {
		t.Fatal("the template's memory was left with the VM")
	}
}

func countVMs(t *testing.T, m *Manager, want int) {
	t.Helper()
	if vms := m.list(""); len(vms) != want {
		t.Fatalf("want %d VMs: %+v", want, vms)
	}
}

func bootsOf(h *fakeHost) (loads, boots int) {
	h.mu.Lock()
	ids := map[string]bool{}
	for _, f := range h.vms {
		ids[f.id] = true
	}
	h.mu.Unlock()
	for id := range ids {
		l, b := h.loads(id)
		loads, boots = loads+l, boots+b
	}
	return loads, boots
}

var envKV = map[string]string{"K": "v"}

func TestWarmCreateThatFailsBootsColdOnce(t *testing.T) {
	for name, c := range map[string]struct {
		uffd  bool
		hooks []func(*fakeFC)
		loads int
	}{
		"dies after both loads":         {true, []func(*fakeFC){dies, dies}, 2},
		"dies after a write":            {true, []func(*fakeFC){diesAfterAWrite}, 1},
		"dies mapped from the file":     {false, []func(*fakeFC){dies, dies}, 2},
		"Firecracker refuses the state": {false, []func(*fakeFC){takeAgentSock}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			m, h, warm := withTemplate(t, func(cf *Config) { cf.UffdRestore = c.uffd })
			h.nextLoads(c.hooks...)
			v := mustCreate(t, m, CreateReq{Team: "t", Env: envKV})
			countVMs(t, m, 1)
			isColdVM(t, m, h, v, c.loads)
			if exists(warm) {
				t.Fatal("the template that failed was kept")
			}
			noLeaks(t, m, h)
			if _, err := m.Stop(context.Background(), v.ID, ""); err != nil {
				t.Fatal(err)
			}
			if v, err := m.Start(context.Background(), v.ID, nil); err != nil || !v.AgentReady {
				t.Fatalf("stop and start: %+v %v", v, err)
			}
		})
	}
}

func TestWarmCreateWhoseColdBootFailsTooLeavesNothing(t *testing.T) {
	m, h, warm := withTemplate(t, nil)
	h.nextLoads(dies, dies)
	h.mu.Lock()
	h.failStart = h.starts + 3
	starts := h.starts
	h.mu.Unlock()
	_, err := m.Create(context.Background(), CreateReq{Team: "t"})
	if err == nil || !strings.Contains(err.Error(), "fake: start") || !strings.Contains(err.Error(), "firecracker ended right after the load") {
		t.Fatalf("want both reasons: %v", err)
	}
	if h.starts != starts+3 {
		t.Fatalf("%d VMMs, want two loads and one cold boot", h.starts-starts)
	}
	countVMs(t, m, 0)
	if exists(warm) {
		t.Fatal("the template that failed was kept")
	}
	noLeaks(t, m, h)
	mustCreate(t, m, CreateReq{Team: "t"})
}

// Creates side by side: the first that fails deletes the template the others copy from.
func TestWarmCreateWhoseTemplateGoesBootsCold(t *testing.T) {
	m, h, warm := withTemplate(t, nil)
	var v VM
	err := atStages(func(ctx context.Context) (err error) {
		v, err = m.Create(ctx, CreateReq{Team: "t", Env: envKV})
		return err
	}, func(_ int, name string) {
		if name == "alloc" {
			os.RemoveAll(warm)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	countVMs(t, m, 1)
	isColdVM(t, m, h, v, 0)
	noLeaks(t, m, h)
}

func TestWarmBatchThatFailsBootsCold(t *testing.T) {
	m, h, _ := withTemplate(t, nil)
	h.nextLoads(diesAfterAWrite, diesAfterAWrite, diesAfterAWrite)
	vms, err := m.CreateBatch(context.Background(), CreateReq{Team: "t", Count: 3, Env: envKV})
	if err != nil {
		t.Fatal(err)
	}
	countVMs(t, m, 3)
	for _, v := range vms {
		loads, _ := h.loads(v.ID) // 0: a neighbour had deleted the template
		isColdVM(t, m, h, v, min(loads, 1))
	}
	noLeaks(t, m, h)
}

func TestDeadSpareAndDeadTemplateBootCold(t *testing.T) {
	m, h, s := spareManager(t, nil)
	h.Kill(s.PID)
	h.nextLoads(dies, dies)
	v := mustCreate(t, m, CreateReq{Team: "t", Env: envKV})
	if v.ID == s.ID {
		t.Fatal("the dead spare was handed out")
	}
	isColdVM(t, m, h, v, 2)
	if _, err := m.get(s.ID); err == nil {
		t.Fatal("the dead spare was kept")
	}
}

// The next boatd deletes or fails a VM that was being created, and restarts one that ran.
func TestColdBootAfterATemplateCountsAsCreating(t *testing.T) {
	m, h, _ := withTemplate(t, nil)
	h.nextLoads(diesAfterAWrite)
	seen := false
	if err := atStages(func(ctx context.Context) error { _, err := m.Create(ctx, CreateReq{Team: "t"}); return err }, func(_ int, name string) {
		if name == "clean" {
			seen = true
			if v := onDisk(t, m, m.list("t")[0].ID); v.State != Creating {
				t.Errorf("recorded as %s", v.State)
			}
		}
	}); err != nil || !seen {
		t.Fatal(err, seen)
	}
}

// What boatd restores for itself is of no use cold: a spare, and the run that records a
// template's working set.
func TestNoColdBootForBoatdsOwnVMs(t *testing.T) {
	m, h, warm := withTemplate(t, nil)
	_, before := bootsOf(h)
	h.nextLoads(dies, dies)
	if err := m.buildSpare(context.Background(), testSpare(m)); err == nil {
		t.Fatal("a spare that died twice was built")
	}
	h.nextLoads(dies, dies)
	if err := m.recordWarmWS(context.Background(), m.cfg.DefaultImage, m.cfg.DefaultSize); err == nil {
		t.Fatal("a template that died twice was recorded")
	}
	if _, boots := bootsOf(h); boots != before || !exists(warm) {
		t.Fatal("cold booted, or the template is gone")
	}
}

func TestNoColdBootWithoutAClientOrRoom(t *testing.T) {
	m, h, warm := withTemplate(t, func(c *Config) { c.Teams = map[string]TeamPolicy{"full": {MaxVMs: 1}} })
	ctx, cancel := context.WithCancel(context.Background())
	h.nextLoads(dies, func(f *fakeFC) { cancel(); dies(f) })
	_, before := bootsOf(h)
	if _, err := m.Create(ctx, CreateReq{Team: "t"}); err == nil {
		t.Fatal("a create that died twice succeeded without a cold boot")
	}
	if _, boots := bootsOf(h); boots != before {
		t.Fatal("booted for a client that is gone")
	}
	mustCreate(t, m, CreateReq{Team: "full"})
	h.mu.Lock()
	starts := h.starts
	h.mu.Unlock()
	if _, err := m.Create(context.Background(), CreateReq{Team: "full"}); err == nil {
		t.Fatal("maxVMs 1 admitted two")
	}
	if h.starts != starts || !exists(warm) {
		t.Fatal("a refused create started a VMM or cost the template")
	}
	noLeaks(t, m, h)
}

// A fork, a create from a snapshot and a resume have memory to lose: they fail instead.
func TestNoColdBootForSavedMemory(t *testing.T) {
	m, h, _ := withTemplate(t, nil)
	p := mustCreate(t, m, CreateReq{Team: "t"})
	sn, err := m.CreateSnapshot(context.Background(), p.ID, "s")
	if err != nil {
		t.Fatal(err)
	}
	for name, op := range map[string]func() error{
		"fork": func() error { _, err := m.Fork(context.Background(), p.ID, "", "", nil); return err },
		"snapshot": func() error {
			_, err := m.Create(context.Background(), CreateReq{Team: "t", Snapshot: sn.ID})
			return err
		},
		"resume": func() error {
			if _, err := m.Stop(context.Background(), p.ID, ""); err != nil {
				t.Fatal(err)
			}
			_, err := m.Start(context.Background(), p.ID, nil)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			h.nextLoads(dies, dies)
			_, before := bootsOf(h)
			if err := op(); err == nil {
				t.Fatal("it came up without its memory")
			}
			if _, boots := bootsOf(h); boots != before {
				t.Fatal("cold booted")
			}
			if v, _ := m.get(p.ID); v.State != Running {
				if _, err := m.Start(context.Background(), p.ID, nil); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
