package main

import (
	"context"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// A client that goes away: before a VM is committed to the operation nothing starts, after
// that the operation finishes.

// hangUpAt runs f, whose client goes away while the guest agent holds the first op.
func hangUpAt(h *fakeHost, op string, f func(context.Context) error) error {
	ctx, hangUp := context.WithCancel(context.Background())
	defer hangUp()
	reached, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	h.set(func() {
		h.onOp = func(got string) {
			if got == op {
				once.Do(func() { close(reached); <-release })
			}
		}
	})
	defer h.set(func() { h.onOp = nil })
	errc := make(chan error, 1)
	go func() { errc <- f(ctx) }()
	select {
	case <-reached:
	case err := <-errc:
		return errors.Join(errors.New("it never sent "+op), err)
	}
	hangUp()
	close(release)
	return <-errc
}

// Every way to a new VM from memory: the copy gets its own identity all the same.
func TestCopyFinishesWithoutItsClient(t *testing.T) {
	for name, up := range map[string]func(context.Context, *testing.T, *Manager, VM) func(context.Context) (VM, error){
		"create from a snapshot": func(bg context.Context, t *testing.T, m *Manager, p VM) func(context.Context) (VM, error) {
			s, err := m.CreateSnapshot(bg, p.ID, "s")
			if err != nil {
				t.Fatal(err)
			}
			return func(ctx context.Context) (VM, error) { return m.Create(ctx, CreateReq{Team: "t", Snapshot: s.ID}) }
		},
		"batch": func(bg context.Context, t *testing.T, m *Manager, p VM) func(context.Context) (VM, error) {
			s, err := m.CreateSnapshot(bg, p.ID, "s")
			if err != nil {
				t.Fatal(err)
			}
			return func(ctx context.Context) (VM, error) {
				vms, err := m.CreateBatch(ctx, CreateReq{Team: "t", Snapshot: s.ID, Count: 1})
				if err != nil {
					return VM{}, err
				}
				return vms[0], nil
			}
		},
		"fork": func(_ context.Context, _ *testing.T, m *Manager, p VM) func(context.Context) (VM, error) {
			return func(ctx context.Context) (VM, error) { return m.Fork(ctx, p.ID, "", "", nil) }
		},
		"release": func(bg context.Context, t *testing.T, m *Manager, p VM) func(context.Context) (VM, error) {
			c, err := m.fork(bg, p.ID, "", "", nil, true)
			if err != nil {
				t.Fatal(err)
			}
			return func(ctx context.Context) (VM, error) { return m.releaseCopy(ctx, c.ID, nil, false) }
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, h, p := runningVM(t, nil)
			run := up(context.Background(), t, m, p)
			var c VM
			err := hangUpAt(h, "health", func(ctx context.Context) (err error) { c, err = run(ctx); return err })
			if err != nil {
				t.Fatal(err)
			}
			if c, _ = m.get(c.ID); c.State != Running || !c.AgentReady || c.NeedIdentity || c.Error != "" {
				t.Fatalf("%+v", c)
			}
			if n := len(h.fcOf(t, m, c.ID).idents); n != 1 {
				t.Fatalf("%d set_identity, want 1", n)
			}
			keepsData(t, m, c.ID)
		})
	}
}

func TestWarmCreateFinishesWithoutItsClient(t *testing.T) {
	m, h := newTestManager(t, nil)
	warmed(t, m)
	warm := m.warmTemplate(m.cfg.DefaultImage, m.cfg.DefaultSize)
	var v VM
	err := hangUpAt(h, "set_identity", func(ctx context.Context) (err error) { v, err = m.Create(ctx, CreateReq{Team: "t"}); return err })
	if !exists(filepath.Join(warm, memFile)) {
		t.Error("the shared template went with one client's connection")
	}
	if err != nil || v.State != Running || !v.AgentReady || v.NeedIdentity || v.Error != "" {
		t.Fatalf("%+v %v", v, err)
	}
}

func TestSpareIsTakenWithoutItsClient(t *testing.T) {
	m, h, s := spareManager(t, nil)
	var v VM
	err := hangUpAt(h, "set_identity", func(ctx context.Context) (err error) { v, err = m.Create(ctx, CreateReq{Team: "t"}); return err })
	if err != nil || v.ID != s.ID || v.State != Running || !v.AgentReady || v.NeedIdentity {
		t.Fatalf("%+v %v", v, err)
	}
}

// touchDisk is a guest that writes: its memory may not be loaded again.
func touchDisk(t *testing.T, f *fakeFC) {
	t.Helper()
	fh, err := os.OpenFile(filepath.Join(f.root, diskFile), os.O_RDWR, 0)
	if err != nil {
		t.Error(err)
		return
	}
	defer fh.Close()
	b := make([]byte, 1)
	if _, err = fh.ReadAt(b, 0); err == nil {
		_, err = fh.WriteAt(b, 0) // the same byte again is a write, too
	}
	if err != nil {
		t.Error(err)
	}
}

// A client, or a boatd that shuts down while it resumes VMs, goes away during the load.
func TestCancelledLoadKeepsTheMemory(t *testing.T) {
	m, h, id := stoppedVM(t, nil)
	ctx, hangUp := context.WithCancel(context.Background())
	defer hangUp()
	h.nextLoads(func(f *fakeFC) { touchDisk(t, f); hangUp() })
	v, err := m.Start(ctx, id, map[string]string{"K": "v"})
	if err != nil || v.State != Running || !v.AgentReady || v.Error != "" {
		t.Errorf("start: %+v %v", v, err)
	}
	if isKept(m, id) {
		t.Fatal("a running guest's memory was set aside for a lost connection")
	}
	f := h.fcOf(t, m, id)
	f.mu.Lock()
	env := f.env["K"]
	f.mu.Unlock()
	if clock := f.called("agent set_clock"); env != "v" || !clock {
		t.Fatalf("env %v, clock set: %t", env, clock)
	}
	if loads, boots := h.loads(id); loads != 1 || boots != 1 {
		t.Fatalf("%d loads, %d boots", loads, boots)
	}
	keepsData(t, m, id)
	noLeaks(t, m, h)
}

func TestCancelledBeforeTheCommitStartsNothing(t *testing.T) {
	gone, hangUp := context.WithCancel(context.Background())
	hangUp()
	for name, run := range map[string]func(*Manager, VM) error{
		"start":  func(m *Manager, v VM) error { _, err := m.Start(gone, v.ID, nil); return err },
		"create": func(m *Manager, v VM) error { _, err := m.Create(gone, CreateReq{Team: "t"}); return err },
		"batch": func(m *Manager, v VM) error {
			_, err := m.CreateBatch(gone, CreateReq{Team: "t", Count: 2})
			return err
		},
		"fork": func(m *Manager, v VM) error { _, err := m.Fork(gone, v.ID, "", "", nil); return err },
	} {
		t.Run(name, func(t *testing.T) {
			m, h, id := stoppedVM(t, nil)
			before := h.starts
			v, _ := m.get(id)
			if err := run(m, v); !errors.Is(err, context.Canceled) {
				t.Fatalf("%v", err)
			}
			if x, _ := m.get(id); x.State != Stopped || !x.HasSnapshot || !hasMemory(m, id) || h.starts != before || len(m.list("t")) != 1 {
				t.Fatalf("%+v, %d VMMs started, %d VMs", x, h.starts-before, len(m.list("t")))
			}
			keepsData(t, m, id)
		})
	}
	t.Run("release", func(t *testing.T) {
		m, _, p := runningVM(t, nil)
		c, err := m.fork(context.Background(), p.ID, "", "", nil, true)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := m.releaseCopy(gone, c.ID, nil, false); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		if x, _ := m.get(c.ID); !x.PendingCopy || !x.CopyReady {
			t.Fatalf("%+v", x)
		}
	})
	t.Run("spare and template", func(t *testing.T) {
		m, _, s := spareManager(t, nil)
		if _, err := m.Create(gone, CreateReq{Team: "t"}); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		if x, err := m.get(s.ID); err != nil || !x.Spare {
			t.Fatalf("the spare went: %+v %v", x, err)
		}
		if m.warmTemplate(m.cfg.DefaultImage, m.cfg.DefaultSize) == "" {
			t.Fatal("the template went")
		}
	})
}

// boatd's own shutdown waits for a VM on its way up, whose limits are its own, and saves it.
func TestShutdownSavesAVMThatIsStarting(t *testing.T) {
	m, h, id := stoppedVM(t, nil)
	if _, err := m.update(id, "", func(x *VM) { x.ResumeOnBoot = true }); err != nil {
		t.Fatal(err)
	}
	ctx, shutdown := context.WithCancel(context.Background())
	loading, release := make(chan struct{}), make(chan struct{})
	h.nextLoads(func(f *fakeFC) { touchDisk(t, f); close(loading); <-release })
	m.resumeAll(ctx)
	<-loading
	shutdown()
	done := make(chan struct{})
	go func() { m.stopAll(context.Background(), shutdownReason); close(done) }()
	eventually(t, "the shutdown to wait for the start", func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.lockRefs[id] == 2
	})
	close(release)
	<-done
	if v, _ := m.get(id); v.State != Stopped || !v.HasSnapshot || !v.ResumeOnBoot || !hasMemory(m, id) || isKept(m, id) {
		t.Fatalf("%+v", v)
	}
	keepsData(t, m, id)
}

// The dashboard offers Stop for a VM in stopping: beside a stop that is doing well, a second
// one, forced or not, waits and changes nothing.
func TestASecondStopLeavesAHealthyStopAlone(t *testing.T) {
	for _, force := range []bool{false, true} {
		m, h, v := runningVM(t, nil)
		dumping, release := make(chan struct{}), make(chan struct{})
		h.set(func() { h.onSnap = func(*fakeFC) { close(dumping); <-release } })
		errs := make(chan error, 2)
		go func() { _, err := m.Stop(context.Background(), v.ID, "api"); errs <- err }()
		<-dumping
		go func() {
			var err error
			if force {
				_, err = m.stop(context.Background(), v.ID, "force", true)
			} else {
				_, err = m.Stop(context.Background(), v.ID, "api")
			}
			errs <- err
		}()
		eventually(t, "the second stop to wait", func() bool {
			m.mu.Lock()
			defer m.mu.Unlock()
			return m.lockRefs[v.ID] == 2
		})
		close(release)
		if err := errors.Join(<-errs, <-errs); err != nil {
			t.Fatal(err)
		}
		if x, _ := m.get(v.ID); x.State != Stopped || !x.HasSnapshot || !hasMemory(m, v.ID) {
			t.Fatalf("force %t: %+v", force, x)
		}
		keepsData(t, m, v.ID)
	}
}

// A client that leaves during the dump: what it asked for is finished, and its source runs on.
func TestForkAndSnapshotOutliveTheirClientDuringTheDump(t *testing.T) {
	for name, run := range map[string]func(context.Context, *Manager, string) (VM, error){
		"fork": func(ctx context.Context, m *Manager, id string) (VM, error) { return m.Fork(ctx, id, "", "", nil) },
		"snapshot": func(ctx context.Context, m *Manager, id string) (VM, error) {
			s, err := m.CreateSnapshot(ctx, id, "s")
			if err != nil || !s.HasMem {
				return VM{}, errors.Join(errors.New("no memory in the snapshot"), err)
			}
			return m.Create(context.Background(), CreateReq{Team: "t", Snapshot: s.ID})
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, h, p := runningVM(t, nil)
			ctx, hangUp := context.WithCancel(context.Background())
			defer hangUp()
			h.set(func() { h.onSnap = func(*fakeFC) { hangUp() } })
			c, err := run(ctx, m, p.ID)
			if err != nil || c.State != Running || !c.AgentReady || c.NeedIdentity {
				t.Fatalf("%+v %v", c, err)
			}
			if n := len(h.fcOf(t, m, c.ID).idents); n != 1 {
				t.Fatalf("%d set_identity, want 1", n)
			}
			if x, _ := m.get(p.ID); x.State != Running || h.fc(p.PID).isPaused() || x.DiffOK != m.cfg.DiffSnapshots {
				t.Fatalf("the source: %+v", x)
			}
			keepsData(t, m, c.ID)
			noLeaks(t, m, h)
		})
	}
}

// Only the caller of a prepare learns the copy's id. If it has gone, nobody can release it.
func TestPreparedCopyOfAClientThatLeftIsDropped(t *testing.T) {
	for _, what := range []string{"fork", "snapshots"} {
		t.Run(what, func(t *testing.T) {
			m, h, p := runningVM(t, nil)
			ctx, hangUp := context.WithCancel(context.Background())
			defer hangUp()
			h.set(func() { h.onSnap = func(*fakeFC) { hangUp() } })
			req := httptest.NewRequest("POST", "/v1/vms/"+p.ID+"/"+what+"/prepare", strings.NewReader("{}"))
			m.routes().ServeHTTP(httptest.NewRecorder(), req.WithContext(ctx))
			if vms, snaps := m.list(""), m.Snapshots(p.ID); len(vms) != 1 || len(snaps) != 0 {
				t.Fatalf("left behind: %+v %+v", vms, snaps)
			}
			if x, _ := m.get(p.ID); x.State != Running || h.fc(p.PID).isPaused() || x.DiffOK != m.cfg.DiffSnapshots {
				t.Fatalf("the source: %+v", x)
			}
		})
	}
}
