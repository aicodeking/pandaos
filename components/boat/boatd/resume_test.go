package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A restore whose VMM ends before its guest answered (resume.go).

func dies(f *fakeFC) { f.h.Kill(f.pid) }

func (h *fakeHost) nextLoads(hooks ...func(*fakeFC)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.dieAfter = hooks
}

// loads counts the VMMs of id that were told to load a snapshot, and those that cold booted.
func (h *fakeHost) loads(id string) (loads, boots int) {
	h.mu.Lock()
	var fcs []*fakeFC
	for _, f := range h.vms {
		if f.id == id {
			fcs = append(fcs, f)
		}
	}
	h.mu.Unlock()
	for _, f := range fcs {
		if f.called("PUT /snapshot/load") {
			loads++
		}
		if f.called("PUT /actions") {
			boots++
		}
	}
	return loads, boots
}

// stoppedVM has a memory snapshot and a file on its disk. Its loads so far: none.
func stoppedVM(t *testing.T, mod func(*Config)) (*Manager, *fakeHost, string) {
	t.Helper()
	m, h := newTestManager(t, mod)
	v := mustCreate(t, m, CreateReq{Team: "t"})
	putKeep(t, m, v.ID)
	if _, err := m.Stop(context.Background(), v.ID, ""); err != nil {
		t.Fatal(err)
	}
	return m, h, v.ID
}

func hasMemory(m *Manager, id string) bool {
	return exists(filepath.Join(m.root(id), vmstate)) && exists(filepath.Join(m.root(id), memFile))
}

func isKept(m *Manager, id string) bool {
	d := filepath.Join(m.vmDir(id), keptDir)
	return exists(filepath.Join(d, vmstate)) && exists(filepath.Join(d, memFile))
}

func TestResumeThatDiesBeforeTheAnswerIsLoadedOnceMore(t *testing.T) {
	m, h, id := stoppedVM(t, nil)
	h.nextLoads(dies)
	v, err := m.Start(context.Background(), id, nil)
	if err != nil || v.State != Running || !v.AgentReady || v.Error != "" {
		t.Fatalf("start: %+v %v", v, err)
	}
	if loads, boots := h.loads(id); loads != 2 || boots != 1 { // the boot is the create's
		t.Fatalf("%d loads, %d boots", loads, boots)
	}
	if hasMemory(m, id) || isKept(m, id) {
		t.Fatal("vmstate outlived the guest's answer")
	}
	keepsData(t, m, id)
	noLeaks(t, m, h)
}

func TestResumeThatDiesTwiceKeepsItsMemory(t *testing.T) {
	m, h, id := stoppedVM(t, nil)
	h.nextLoads(dies, dies)
	_, err := m.Start(context.Background(), id, nil)
	if err == nil || !strings.Contains(err.Error(), "saved memory is intact") {
		t.Fatalf("start: %v", err)
	}
	v, _ := m.get(id)
	if v.State != Stopped || !v.HasSnapshot || v.PID != 0 || !strings.Contains(v.Error, "saved memory is intact") || !hasMemory(m, id) {
		t.Fatalf("after two deaths: %+v", v)
	}
	if loads, _ := h.loads(id); loads != 2 {
		t.Fatalf("%d loads in one start, want 2", loads)
	}
	noLeaks(t, m, h)
	eventually(t, "the kept memory to be durable", func() bool { return onDisk(t, m, id).SnapSynced })
	m.closeWatches()
	m2, err := newManager(m.cfg, h.run, h) // a boatd restart does not cost it either
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m2.closeWatches)
	v, err = m2.Start(context.Background(), id, nil)
	if err != nil || !v.AgentReady || v.Error != "" {
		t.Fatalf("the next start: %+v %v", v, err)
	}
	if loads, boots := h.loads(id); loads != 3 || boots != 1 {
		t.Fatalf("%d loads, %d boots: the next start must restore", loads, boots)
	}
	keepsData(t, m2, id)
}

// Each way a guest can have done something before its VMM ended forbids a second load.
func TestNoSecondLoadAfterTheGuestDidSomething(t *testing.T) {
	for name, act := range map[string]func(*testing.T, *fakeFC){
		"a connection was accepted": func(_ *testing.T, f *fakeFC) { agentHeard(filepath.Join(f.root, vsockUDS)) },
		"sent network traffic":      func(_ *testing.T, f *fakeFC) { f.h.mu.Lock(); f.h.frames = 1; f.h.mu.Unlock() },
		"written to its disk": func(t *testing.T, f *fakeFC) {
			fh, err := os.OpenFile(filepath.Join(f.root, diskFile), os.O_RDWR, 0)
			if err == nil {
				b := make([]byte, 1) // the same byte again is a write, too
				_, err = fh.ReadAt(b, 0)
				if err == nil {
					_, err = fh.WriteAt(b, 0)
				}
				fh.Close()
			}
			if err != nil {
				t.Error(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, h, id := stoppedVM(t, nil)
			h.nextLoads(func(f *fakeFC) { act(t, f); dies(f) })
			_, err := m.Start(context.Background(), id, nil)
			if err == nil || !strings.Contains(err.Error(), "may already have run") {
				t.Fatalf("start: %v", err)
			}
			if says := strings.Contains(err.Error(), "files on the disk are intact"); says == (name == "written to its disk") {
				t.Fatalf("intact disk said: %t: %v", says, err)
			}
			v, _ := m.get(id)
			if v.State != Stopped || v.HasSnapshot || hasMemory(m, id) || !isKept(m, id) || !strings.Contains(v.Error, "kept on the host") {
				t.Fatalf("after the death: %+v, kept %t", v, isKept(m, id))
			}
			if loads, _ := h.loads(id); loads != 1 {
				t.Fatalf("%d loads of a memory that had run", loads)
			}
			noLeaks(t, m, h)
			h.mu.Lock()
			h.frames = 0
			h.mu.Unlock()
			keepsData(t, m, id) // starts it
			if loads, boots := h.loads(id); loads != 1 || boots != 2 {
				t.Fatalf("%d loads, %d boots: the next start boots from the disk", loads, boots)
			}
			if !isKept(m, id) {
				t.Fatal("a start dropped the kept memory")
			}
			if _, err := m.Stop(context.Background(), id, ""); err != nil {
				t.Fatal(err)
			}
			if isKept(m, id) || !hasMemory(m, id) {
				t.Fatal("the next memory save must replace the kept one")
			}
		})
	}
}

// The guest answered, so its memory has moved on: a VMM that ends now is a plain exit.
func TestNoSecondLoadAfterTheAnswer(t *testing.T) {
	m, h, id := stoppedVM(t, nil)
	err := atStages(func(ctx context.Context) error { _, err := m.Start(ctx, id, nil); return err }, func(_ int, name string) {
		if name == "agent" {
			v, _ := m.get(id)
			h.Kill(v.PID)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, "the exit to be recorded", func() bool { v, _ := m.get(id); return v.State == Stopped })
	if v, _ := m.get(id); v.HasSnapshot || hasMemory(m, id) || isKept(m, id) {
		t.Fatalf("%+v", v)
	}
	keepsData(t, m, id)
	if loads, boots := h.loads(id); loads != 1 || boots != 2 {
		t.Fatalf("%d loads, %d boots", loads, boots)
	}
}

// killedAt ends boatd (not its VMMs) when op reaches the stage.
func killedAt(t *testing.T, m *Manager, h *fakeHost, id, stage string) *Manager {
	t.Helper()
	crashed := make(chan struct{})
	go atStages(func(ctx context.Context) error { _, err := m.Start(ctx, id, nil); return err }, func(_ int, name string) {
		if name == stage {
			close(crashed)
			select {}
		}
	})
	<-crashed
	m.closeWatches()
	return m
}

func nextBoatd(t *testing.T, m *Manager, h *fakeHost) *Manager {
	t.Helper()
	m2, err := newManager(m.cfg, h.run, h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m2.closeWatches)
	return m2
}

// boatd is killed after the load and before the answer. The next one cannot know what the
// guest did, so it never loads that memory again, whether the VMM lives or not.
func TestBoatdKilledBetweenLoadAndAnswer(t *testing.T) {
	for _, stage := range []string{"load", "publish"} { // the record says starting, then running
		for _, died := range []bool{false, true} {
			t.Run(stage+map[bool]string{true: "/vmm died", false: "/vmm lives"}[died], func(t *testing.T) {
				m, h, id := stoppedVM(t, nil)
				killedAt(t, m, h, id, stage)
				if !hasMemory(m, id) {
					t.Fatal("vmstate went before the guest answered")
				}
				if died {
					killAll(h)
				}
				m2 := nextBoatd(t, m, h)
				if v, _ := m2.get(id); !died && stage == "publish" { // adopted; it answers now
					if v.State != Running {
						t.Fatalf("not adopted: %+v", v)
					}
					eventually(t, "vmstate to go with the answer", func() bool { return !hasMemory(m2, id) })
				} else if v.State != Stopped || v.HasSnapshot || hasMemory(m2, id) || !isKept(m2, id) || !strings.Contains(v.Error, "may already have run") {
					t.Fatalf("%+v, kept %t", v, isKept(m2, id))
				}
				noLeaks(t, m2, h)
				keepsData(t, m2, id)
				if loads, _ := h.loads(id); loads != 1 {
					t.Fatalf("%d loads of a memory that may have run", loads)
				}
			})
		}
	}
}

// An adopted VM that dies before it answered the new boatd keeps its memory, too.
func TestAdoptedAndDeadBeforeTheAnswer(t *testing.T) {
	m, h, id := stoppedVM(t, nil)
	killedAt(t, m, h, id, "publish")
	h.mu.Lock()
	h.hangOps = map[string]bool{"health": true}
	h.mu.Unlock()
	m2 := nextBoatd(t, m, h)
	v, _ := m2.get(id)
	h.Kill(v.PID)
	eventually(t, "the exit to be recorded", func() bool { v, _ := m2.get(id); return v.State == Stopped })
	if v, _ := m2.get(id); v.HasSnapshot || !isKept(m2, id) || v.Error == "" {
		t.Fatalf("%+v, kept %t", v, isKept(m2, id))
	}
}

// boatd is killed before the VMM was told to load: that memory never ran.
func TestBoatdKilledBeforeTheLoad(t *testing.T) {
	m, h, id := stoppedVM(t, nil)
	eventually(t, "the snapshot to be durable", func() bool { return onDisk(t, m, id).SnapSynced })
	killedAt(t, m, h, id, "fence")
	eventually(t, "the load mark", func() bool { return m.mayHaveRun(id) }) // written beside the start: it would come after the remove
	os.Remove(filepath.Join(m.vmDir(id), loadMark))                         // as if it had not got that far
	m2 := nextBoatd(t, m, h)
	keepsData(t, m2, id)
	if loads, _ := h.loads(id); loads != 1 {
		t.Fatalf("%d loads", loads)
	}
}

// The host goes down after a resume. The synced record of the stop and vmstate are back,
// the guest's writes too: the mark, which was synced before the load, tells.
func TestHostCrashAfterAResumeDoesNotLoadAgain(t *testing.T) {
	m, h, id := stoppedVM(t, nil)
	eventually(t, "the snapshot to be durable", func() bool { return onDisk(t, m, id).SnapSynced })
	rec, err := os.ReadFile(filepath.Join(m.vmDir(id), "vm.json"))
	if err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(m.root(id), vmstate)
	if err := os.Link(state, state+".disk"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Start(context.Background(), id, nil); err != nil {
		t.Fatal(err)
	}
	m.closeWatches()
	killAll(h)
	for _, err := range []error{os.Rename(state+".disk", state), os.WriteFile(filepath.Join(m.vmDir(id), "vm.json"), rec, 0o600),
		os.WriteFile(filepath.Join(m.cfg.StateDir, hostBoot), []byte("another boot"), 0o600)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	m2 := nextBoatd(t, m, h)
	if v, _ := m2.get(id); v.State != Stopped || v.HasSnapshot || !isKept(m2, id) || v.Error == "" {
		t.Fatalf("%+v", v)
	}
	keepsData(t, m2, id)
	if loads, _ := h.loads(id); loads != 1 {
		t.Fatalf("%d loads", loads)
	}
}

// A fork is retried the same way. If it fails for good, a later start may restore it, but
// never without its own identity: it would answer with its parent's SSH host keys.
func TestForkThatDiesBeforeTheAnswer(t *testing.T) {
	m, h := newTestManager(t, nil)
	p := mustCreate(t, m, CreateReq{Team: "t"})
	putKeep(t, m, p.ID)
	h.nextLoads(dies)
	c, err := m.Fork(context.Background(), p.ID, "", "", nil)
	if err != nil || !c.AgentReady || c.NeedIdentity || len(h.fcOf(t, m, c.ID).idents) != 1 {
		t.Fatalf("fork: %+v %v", c, err)
	}
	h.nextLoads(dies, dies)
	if _, err := m.Fork(context.Background(), p.ID, "twice", "", nil); err == nil {
		t.Fatal("a fork that died twice succeeded")
	}
	for _, c = range m.list("t") {
		if c.Name == "twice" {
			break
		}
	}
	if c.State != Error || !c.HasSnapshot || !c.NeedIdentity {
		t.Fatalf("%+v", c)
	}
	noLeaks(t, m, h)
	c, err = m.Start(context.Background(), c.ID, nil)
	if err != nil || c.NeedIdentity || len(h.fcOf(t, m, c.ID).idents) != 1 {
		t.Fatalf("start of the failed fork: %+v %v", c, err)
	}
	keepsData(t, m, c.ID)
	if v, _ := m.get(p.ID); v.State != Running {
		t.Fatalf("parent: %+v", v)
	}
}

// Firecracker's refusal of the memory file is an answer: no retry. The start boots from the
// disk as before, and the memory is set aside, not deleted. (A refused paged load is retried
// from the file: resume_backend_test.go.)
func TestRefusedLoadIsNotRetried(t *testing.T) {
	m, h, id := stoppedVM(t, func(c *Config) { c.UffdRestore = false })
	h.nextLoads(takeAgentSock) // startAgent then fails: the socket's path is taken
	v, err := m.Start(context.Background(), id, nil)
	if err != nil || !v.AgentReady {
		t.Fatalf("start: %+v %v", v, err)
	}
	if loads, boots := h.loads(id); loads != 1 || boots != 2 {
		t.Fatalf("%d loads, %d boots", loads, boots)
	}
	if hasMemory(m, id) || !isKept(m, id) {
		t.Fatal("the refused memory was deleted, not set aside")
	}
}

// A client that goes away during the load costs nobody the memory.
func TestCancelledLoadKeepsTheMemory(t *testing.T) {
	m, h, id := stoppedVM(t, nil)
	ctx, cancel := context.WithCancel(context.Background())
	h.nextLoads(func(*fakeFC) { cancel(); time.Sleep(50 * time.Millisecond) })
	if _, err := m.Start(ctx, id, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("start: %v", err)
	}
	if v, _ := m.get(id); v.State != Stopped || !(v.HasSnapshot && hasMemory(m, id)) && !isKept(m, id) {
		t.Fatalf("%+v", v)
	}
	noLeaks(t, m, h)
	keepsData(t, m, id)
}

func TestTapFrames(t *testing.T) {
	for in, want := range map[string]int64{
		`[{"ifname":"tap0","stats64":{"rx":{"bytes":0,"packets":0,"errors":0,"dropped":0},"tx":{"packets":7}}}]`: 0,
		`[{"ifname":"tap0","stats64":{"rx":{"bytes":9,"packets":2,"errors":1,"dropped":3}}}]`:                    6,
		`[{"ifname":"tap0"}]`: -1, `[{"ifname":"tap0","stats64":{"rx":{}}}]`: -1, `[]`: -1, ``: -1, `[{"ifname":"eth0","stats64":{"rx":{"packets":0}}}]`: -1,
	} {
		n, err := parseTapFrames([]byte(in))
		if (err != nil) != (want < 0) || want >= 0 && n != uint64(want) {
			t.Errorf("%s: %d %v, want %d", in, n, err, want)
		}
	}
}

// stopUnfencedGuests holds no lifecycle lock: watch, woken by its kill, must not
// turn the Error it recorded into a plain stop.
func TestWatchKeepsAQuarantineError(t *testing.T) {
	m, _ := newTestManager(t, nil)
	v, err := m.Create(context.Background(), CreateReq{Team: "t1"})
	if err != nil {
		t.Fatal(err)
	}
	m.procs = &quarantineOnKill{procs: m.procs, m: m, id: v.ID}
	done := make(chan struct{})
	close(done)
	m.watch(v.ID, v.PID, done)
	if got, _ := m.get(v.ID); got.State != Error || got.Error != "quarantined" {
		t.Fatalf("watch overwrote the error: %s %q", got.State, got.Error)
	}
}

// quarantineOnKill records the Error between watch's check and its update.
type quarantineOnKill struct {
	procs
	m  *Manager
	id string
}

func (q *quarantineOnKill) Kill(pid int) {
	q.m.update(q.id, "quarantine failed", func(x *VM) { x.State, x.PID, x.Error = Error, 0, "quarantined" })
}
