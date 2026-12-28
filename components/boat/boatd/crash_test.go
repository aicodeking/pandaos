package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// boatd is killed at every stage of a create, a fork, a fork release, a resume, a stop and a
// named snapshot, once
// with the VMMs surviving it and once with them dying too. The next boatd must leave no
// process, netns, staging file or dir that no VM owns, and must not lose guest data.

const keepPath = "/home/dev/keep"

// crashOp is an operation to interrupt. prepare returns the VM whose data must survive ("": none).
type crashOp struct {
	name    string
	prepare func(t *testing.T, m *Manager) (id string)
	run     func(ctx context.Context, m *Manager, id string) error
}

func crashOps() []crashOp {
	stopped := func(t *testing.T, m *Manager) string {
		v, err := m.Create(context.Background(), CreateReq{Team: "t"})
		if err != nil {
			t.Fatal(err)
		}
		putKeep(t, m, v.ID)
		if _, err := m.Stop(context.Background(), v.ID, ""); err != nil {
			t.Fatal(err)
		}
		saveWS(m.vmDir(v.ID), []pageRange{{0, 4096}}, nil) // so that restores get a pager
		return v.ID
	}
	withData := func(t *testing.T, m *Manager) string {
		id := stopped(t, m)
		if _, err := m.Start(context.Background(), id, nil); err != nil {
			t.Fatal(err)
		}
		return id
	}
	return []crashOp{
		{"create", func(*testing.T, *Manager) string { return "" }, func(ctx context.Context, m *Manager, _ string) error {
			_, err := m.Create(ctx, CreateReq{Team: "t"})
			return err
		}},
		{"create-warm", func(t *testing.T, m *Manager) string {
			warmed(t, m)
			return ""
		}, func(ctx context.Context, m *Manager, _ string) error {
			_, err := m.Create(ctx, CreateReq{Team: "t"})
			return err
		}},
		{"create-warm-cold", func(t *testing.T, m *Manager) string {
			warmed(t, m)
			noRebuild(m)
			m.procs.(*fakeHost).nextLoads(dies, dies)
			return ""
		}, func(ctx context.Context, m *Manager, _ string) error {
			_, err := m.Create(ctx, CreateReq{Team: "t"})
			return err
		}},
		{"spare", func(t *testing.T, m *Manager) string {
			warmed(t, m)
			return ""
		}, func(ctx context.Context, m *Manager, _ string) error { return m.buildSpare(ctx, testSpare(m)) }},
		{"create-spare", func(t *testing.T, m *Manager) string {
			warmed(t, m)
			if err := m.buildSpare(context.Background(), testSpare(m)); err != nil {
				t.Fatal(err)
			}
			return ""
		}, func(ctx context.Context, m *Manager, _ string) error {
			_, err := m.Create(ctx, CreateReq{Team: "t"})
			return err
		}},
		{"fork", withData, func(ctx context.Context, m *Manager, id string) error {
			_, err := m.Fork(ctx, id, "", "", nil)
			return err
		}},
		{"fork-pending", withData, func(ctx context.Context, m *Manager, id string) error {
			c, err := m.fork(ctx, id, "", "", nil, true)
			if err == nil {
				_, err = m.releaseCopy(ctx, c.ID, nil, false)
			}
			return err
		}},
		{"resume", stopped, func(ctx context.Context, m *Manager, id string) error {
			_, err := m.Start(ctx, id, nil)
			return err
		}},
		// The two that write guest memory.
		{"stop", withData, func(ctx context.Context, m *Manager, id string) error {
			_, err := m.Stop(ctx, id, "")
			return err
		}},
		{"snapshot", withData, func(ctx context.Context, m *Manager, id string) error {
			_, err := m.CreateSnapshot(ctx, id, "s")
			return err
		}},
	}
}

func warmed(t *testing.T, m *Manager) {
	t.Helper()
	m.warmSettle, m.cfg.WarmPool = 0, true
	if err := m.buildWarm(context.Background(), m.cfg.DefaultImage, m.cfg.DefaultSize); err != nil {
		t.Fatal(err)
	}
}

func testSpare(m *Manager) spareKey { return spareKey{"t", m.cfg.DefaultImage, m.cfg.DefaultSize} }

func putKeep(t *testing.T, m *Manager, id string) {
	t.Helper()
	if _, err := agentCall(context.Background(), filepath.Join(m.root(id), vsockUDS), map[string]any{"op": "put_file",
		"path": keepPath, "offset": 0, "last": true, "data_b64": b64("keep")}); err != nil {
		t.Fatal(err)
	}
}

// atStages runs f with a timer whose hook sees the n-th stage reached (0-based).
func atStages(f func(context.Context) error, hook func(n int, name string)) error {
	n := 0
	t := &opTimer{at: func(name string) { hook(n, name); n++ }}
	return f(context.WithValue(context.Background(), opTimerKey{}, t))
}

func TestCrashAtEveryStage(t *testing.T) {
	for _, op := range crashOps() {
		var names []string
		m, h := newTestManager(t, func(c *Config) { c.UffdRestore = true })
		m.cloneEarly = true
		id := op.prepare(t, m)
		if err := atStages(func(ctx context.Context) error { return op.run(ctx, m, id) },
			func(_ int, name string) { names = append(names, name) }); err != nil {
			t.Fatalf("%s: %v", op.name, err)
		}
		if want := map[string]int{"resume": 1, "fork": 2, "fork-pending": 2, "stop": 1, "snapshot": 1}[op.name]; len(h.pagers) < want {
			t.Fatalf("%s: %d pagers, want %d: the crashes would miss them", op.name, len(h.pagers), want)
		}
		killAll(h)
		if len(names) < 5 {
			t.Fatalf("%s reports only the stages %v", op.name, names)
		}
		for n, name := range names {
			for _, vmmsDie := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%02d-%s/vmms_die=%t", op.name, n, name, vmmsDie), func(t *testing.T) {
					t.Parallel()
					crashAt(t, op, n, vmmsDie)
				})
			}
		}
	}
}

func crashAt(t *testing.T, op crashOp, at int, vmmsDie bool) {
	m, h := newTestManager(t, func(c *Config) { c.UffdRestore = true })
	m.cloneEarly = true
	id := op.prepare(t, m)
	m.flushUsage()
	crashed, finished := make(chan struct{}), make(chan error, 1)
	go func() {
		finished <- atStages(func(ctx context.Context) error { return op.run(ctx, m, id) }, func(n int, _ string) {
			if n == at {
				close(crashed)
				select {} // a killed boatd runs nothing more, not even its defers
			}
		})
	}()
	select {
	case <-crashed:
	case err := <-finished:
		t.Fatalf("ended before stage %d: %v", at, err)
	}
	m.closeWatches()
	m.mu.Lock()
	for _, clone := range m.memClones { // it would have died with boatd, not written on
		<-clone
	}
	ids := slices.Collect(maps.Keys(m.vms))
	m.mu.Unlock()
	for _, id := range ids { // nor would its load mark
		if _, ok := trials.Load(m.agentSock(id)); ok {
			eventually(t, "the load mark", func() bool {
				b, _ := os.ReadFile(filepath.Join(m.vmDir(id), loadMark))
				key, err := m.stateKey(id)
				return err == nil && string(b) == key
			})
		}
	}
	if vmmsDie {
		killAll(h)
	}
	m2, err := newManager(m.cfg, h.run, h)
	if err != nil {
		t.Fatal(err)
	}
	m2.cloneEarly = true
	t.Cleanup(m2.closeWatches)
	m2.memAvail = m.memAvail
	noLeaks(t, m2, h)
	for _, v := range m2.list("") {
		if v.Spare && v.PID != 0 {
			t.Errorf("%s: a spare survived its boatd", v.ID)
		}
	}
	if v, err := m2.get(id); err == nil && v.State == Running {
		f := h.fc(v.PID)
		eventually(t, "the adopted VM to run", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return !f.paused })
		if f.called("PUT /snapshot/create") && v.DiffOK && !exists(filepath.Join(m2.root(id), memFile)) {
			t.Error("the dirty bitmap went into a lost dump, and the next snapshot is a diff")
		}
	}
	if id != "" {
		keepsData(t, m2, id)
		for _, s := range m2.Snapshots(id) { // a snapshot that is listed must bring the guest back
			c, err := m2.Create(context.Background(), CreateReq{Team: "t", Snapshot: s.ID})
			if err != nil {
				t.Fatalf("create from snapshot %s after the crash: %v", s.ID, err)
			}
			keepsData(t, m2, c.ID)
		}
	}
	for _, v := range m2.list("") {
		if _, err := m2.Delete(context.Background(), v.ID); err != nil {
			t.Fatal(err)
		}
	}
	noLeaks(t, m2, h)
	if left, _ := filepath.Glob(filepath.Join(m2.cfg.StateDir, "vms", "*")); len(left) != 0 {
		t.Fatalf("dirs left after every VM was deleted: %v", left)
	}
}

func killAll(h *fakeHost) {
	h.mu.Lock()
	pids := make([]int, 0, len(h.vms))
	for pid := range h.vms {
		pids = append(pids, pid)
	}
	h.mu.Unlock()
	for _, pid := range pids {
		h.Kill(pid)
	}
}

// noLeaks: every live VMM and netns belongs to a running VM, every dir to a known one.
func noLeaks(t *testing.T, m *Manager, h *fakeHost) {
	t.Helper()
	ids, pids, netns := map[string]bool{}, map[int]bool{}, map[string]bool{}
	for _, v := range m.list("") {
		ids[v.ID] = true
		if v.State == Running {
			pids[v.PID], netns[netnsFor(v.Index)] = true, true
			pids[h.pagerOf(v.PID)] = true
		}
	}
	h.mu.Lock()
	cmds, vms := append([]string(nil), h.cmds...), map[int]string{}
	for pid, f := range h.vms {
		vms[pid] = f.id
	}
	h.mu.Unlock()
	for pid, id := range vms {
		if h.Alive(pid, id) && !pids[pid] {
			t.Errorf("leaked VMM %d of %s", pid, id)
		}
	}
	for ns := range liveNetns(cmds) {
		if !netns[ns] {
			t.Errorf("leaked netns %s", ns)
		}
	}
	dirs, _ := filepath.Glob(filepath.Join(m.cfg.StateDir, "vms", "*"))
	for _, d := range dirs {
		if !ids[filepath.Base(d)] {
			t.Errorf("leaked dir %s", d)
		}
	}
	m.mu.Lock()
	snaps := maps.Clone(m.snaps)
	m.mu.Unlock()
	dirs, _ = filepath.Glob(filepath.Join(m.cfg.StateDir, "snapshots", "*"))
	for _, d := range dirs {
		if _, ok := snaps[filepath.Base(d)]; !ok {
			t.Errorf("leaked snapshot dir %s", d)
		}
	}
	filepath.WalkDir(m.cfg.StateDir, func(p string, _ fs.DirEntry, _ error) error {
		switch b := filepath.Base(p); {
		case b == snapState, b == snapDiff, b == memNew, b == memStage, strings.HasSuffix(b, ".tmp"):
			t.Errorf("leaked staging file %s", p)
		}
		return nil
	})
}

func liveNetns(cmds []string) map[string]bool {
	live := map[string]bool{}
	for _, c := range cmds {
		switch f := strings.Fields(c); {
		case len(f) != 4 || f[1] != "netns":
		case f[2] == "add":
			live[f[3]] = true
		case f[2] == "del":
			delete(live, f[3])
		}
	}
	return live
}

// keepsData: the VM runs (again) and still has the file it was given.
func keepsData(t *testing.T, m *Manager, id string) {
	t.Helper()
	ctx := context.Background()
	if _, err := m.Start(ctx, id, nil); err != nil {
		t.Fatalf("start after the crash: %v", err)
	}
	a, err := dialAgent(ctx, filepath.Join(m.root(id), vsockUDS))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.send(map[string]any{"op": "get_file", "path": keepPath}); err != nil {
		t.Fatal(err)
	}
	raw, _, err := a.recv()
	if want := base64.StdEncoding.EncodeToString([]byte("keep")); err != nil || !strings.Contains(string(raw), want) {
		t.Fatalf("guest data after the crash: %s %v", raw, err)
	}
}

// A ruleset that does not load must not leave the netns built beside it, nor start a VMM.
func TestFailedFenceLeavesNoNetns(t *testing.T) {
	m, h := newTestManager(t, nil)
	h.nftErr = errors.New("nft refuses")
	if _, err := m.Create(context.Background(), CreateReq{Team: "t"}); err == nil {
		t.Fatal("a VM booted without its rules")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if live := liveNetns(h.cmds); len(live) != 0 || h.starts != 0 {
		t.Fatalf("netns left %v, VMMs started %d", live, h.starts)
	}
}

// The exit of a VMM that dies while the next boatd still tries to unpause it is recorded
// at once, not after the last retry.
func TestExitDuringUnpauseIsNoticed(t *testing.T) {
	old := resumeRetries
	resumeRetries = []time.Duration{time.Hour}
	t.Cleanup(func() { resumeRetries = old })
	m, h := newTestManager(t, nil)
	v := mustCreate(t, m, CreateReq{Team: "t"})
	m.closeWatches()
	h.mu.Lock()
	h.failResume = 1
	h.mu.Unlock()
	m2, err := newManager(m.cfg, h.run, h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m2.closeWatches)
	eventually(t, "unpause refused", func() bool { h.mu.Lock(); defer h.mu.Unlock(); return h.failResume == 0 })
	h.Kill(v.PID)
	eventually(t, "exit noticed", func() bool { x, _ := m2.get(v.ID); return x.State == Stopped })
}

// A VMM that dies while its guest is awaited ends the wait: not the whole boot timeout.
func TestDeadVMMEndsTheWaitForItsAgent(t *testing.T) {
	m, h := newTestManager(t, func(c *Config) { c.BootTimeoutS = 600 })
	h.mu.Lock()
	h.hangOps = map[string]bool{"health": true}
	h.mu.Unlock()
	created := make(chan VM, 1)
	go func() {
		v, _ := m.Create(context.Background(), CreateReq{Team: "t"})
		created <- v
	}()
	var v VM
	eventually(t, "the VMM to run", func() bool {
		for _, v = range m.list("t") {
			return v.State == Running
		}
		return false
	})
	h.Kill(v.PID)
	select {
	case <-created:
	case <-time.After(20 * time.Second):
		t.Fatal("the create still waits for a dead VMM")
	}
	eventually(t, "the exit to be recorded", func() bool { x, _ := m.get(v.ID); return x.State == Stopped })
}
