package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// The rule of restart.go, for whatever holds memory.
func TestFateOfMemory(t *testing.T) {
	for _, c := range []struct {
		ran, synced, rebooted bool
		want                  memoryFate
	}{
		{false, false, false, keepMemory}, {false, true, false, keepMemory}, {false, true, true, keepMemory},
		{false, false, true, dropMemory},
		{true, false, false, asideMemory}, {true, true, false, asideMemory}, {true, false, true, asideMemory}, {true, true, true, asideMemory},
	} {
		if got := fateOf(c.ran, c.synced, c.rebooted); got != c.want {
			t.Errorf("%+v: %d", c, got)
		}
	}
}

// A refused stop says that the VM runs on. A disk too full to record that must not make the
// next boatd end it.
func TestGuestOfARefusedStopSurvivesABoatdRestart(t *testing.T) {
	m, h, v := runningVM(t, nil)
	fillsAtInstall(m)
	if _, err := m.Stop(context.Background(), v.ID, ""); err == nil {
		t.Fatal("the stop went through")
	}
	if got := onDisk(t, m, v.ID); got.State != Stopping {
		t.Fatalf("test proves nothing: %s was recorded", got.State)
	}
	m.closeWatches()
	m2 := nextBoatd(t, m, h)
	x, _ := m2.get(v.ID)
	if x.State != Running || x.PID != v.PID || !h.Alive(v.PID, v.ID) || x.DiffOK || x.Error != "" || x.StartedAt == nil {
		t.Fatalf("%+v", x)
	}
	eventually(t, "the guest to run", func() bool { return !h.fc(v.PID).isPaused() })
	keepsData(t, m2, v.ID)
	if loads, boots := h.loads(v.ID); loads != 0 || boots != 1 {
		t.Fatalf("%d loads, %d boots", loads, boots)
	}
	if x, err := m2.Stop(context.Background(), v.ID, ""); err != nil || !x.HasSnapshot {
		t.Fatalf("%+v %v", x, err)
	}
	noLeaks(t, m2, h)
}

// Whatever a stop was doing when boatd ended, a live guest whose memory it had not saved goes on.
func TestBoatdKilledInAStopThatSavedNothing(t *testing.T) {
	for _, at := range []string{"dump.guestsync", "dump.pause", "dump.write", "dump.install"} {
		m, h, v := runningVM(t, nil)
		killedInStop(t, m, v.ID, at)
		m2 := nextBoatd(t, m, h)
		if x, _ := m2.get(v.ID); x.State != Running || x.PID != v.PID || x.DiffOK != (at == "dump.guestsync") { // no dump had begun
			t.Fatalf("%s: %+v", at, x)
		}
		eventually(t, "the guest to run", func() bool { return !h.fc(v.PID).isPaused() })
		if exists(filepath.Join(m2.root(v.ID), snapState)) {
			t.Fatalf("%s: the cut dump is still there", at)
		}
		noLeaks(t, m2, h)
	}
}

// The dump of a pending stop is the guest's memory: it is kept, and that guest stays paused.
func TestPendingDumpOfALiveVMMIsKept(t *testing.T) {
	m, h, v := runningVM(t, nil)
	on := true
	failInstall(m, &on)
	there := make(chan struct{})
	go atStages(func(ctx context.Context) error { _, err := m.Stop(ctx, v.ID, "ttl"); return err }, func(_ int, name string) {
		if name == "stop.save" {
			close(there)
			select {}
		}
	})
	<-there
	m.closeWatches()
	m2 := nextBoatd(t, m, h)
	if x, _ := m2.get(v.ID); x.State != Stopped || !x.SnapPending || h.Alive(v.PID, v.ID) {
		t.Fatalf("%+v", x)
	}
	keepsData(t, m2, v.ID)
	if loads, boots := h.loads(v.ID); loads != 1 || boots != 1 {
		t.Fatalf("%d loads, %d boots", loads, boots)
	}
}

func TestStopCutShortWithItsVMMSaysWhy(t *testing.T) {
	for _, at := range []string{"dump.pause", "dump.install"} {
		m, h, v := runningVM(t, nil)
		killedInStop(t, m, v.ID, at)
		killAll(h)
		m2 := nextBoatd(t, m, h)
		if x, _ := m2.get(v.ID); x.State != Stopped || x.HasSnapshot || x.ResumeOnBoot || !strings.Contains(x.Error, "programs that were running are lost") {
			t.Fatalf("%s: %+v", at, x)
		}
	}
}

// boatd's own shutdown is cut short (systemd's stop timeout): the VM comes back, and a stop
// that somebody asks for later is not undone.
func TestShutdownCutShortBringsTheVMBack(t *testing.T) {
	for _, vmmLives := range []bool{false, true} {
		m, h, v := runningVM(t, nil)
		there := make(chan struct{})
		go atStages(func(ctx context.Context) error {
			_, err := m.stopOpts(ctx, v.ID, shutdownReason, false, false, true)
			return err
		}, func(_ int, name string) {
			if name == "dump.pause" {
				close(there)
				select {}
			}
		})
		<-there
		m.closeWatches()
		if !vmmLives {
			killAll(h)
		}
		m2 := nextBoatd(t, m, h)
		m2.resumeAll(context.Background())
		eventually(t, "the VM to run", func() bool { x, _ := m2.get(v.ID); return x.State == Running && x.AgentReady })
		if x, _ := m2.get(v.ID); (x.PID == v.PID) != vmmLives {
			t.Fatalf("vmm lives %t: %+v", vmmLives, x)
		}
		if _, err := m2.Stop(context.Background(), v.ID, ""); err != nil {
			t.Fatal(err)
		}
		if x := onDisk(t, m2, v.ID); x.ResumeOnBoot {
			t.Fatalf("vmm lives %t: a user's stop would be undone: %+v", vmmLives, x)
		}
	}
}

// That shutdown may have asked the guest to power off, which it does after the next boatd adopted it.
func TestGuestThatPowersOffAfterACutShutdownComesBack(t *testing.T) {
	for _, reason := range []string{shutdownReason, "api"} {
		m, h, v := runningVM(t, nil)
		if _, err := m.update(v.ID, "", func(x *VM) { x.State, x.ShutdownStop = Stopping, reason == shutdownReason }); err != nil {
			t.Fatal(err)
		}
		m.closeWatches()
		m2 := nextBoatd(t, m, h)
		h.Kill(v.PID)
		if reason == shutdownReason {
			eventually(t, "the VM to be back", func() bool { x, _ := m2.get(v.ID); return x.State == Running && x.PID != v.PID && x.AgentReady })
			continue
		}
		eventually(t, "the exit to be recorded", func() bool { x, _ := m2.get(v.ID); return x.State == Stopped })
	}
}

func snapOf(m *Manager, id string) Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snaps[id]
}

// unsynced makes every fsync of saved memory fail with err until the next boatd.
func unsynced(m *Manager, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fsyncSnapFile = func(string) (os.FileInfo, error) { return nil, err }
}

func TestUnsyncedSnapshotAndCopyAcrossRestarts(t *testing.T) {
	ctx := context.Background()
	for _, rebooted := range []bool{false, true} {
		m, h, p := runningVM(t, nil)
		unsynced(m, errors.New("too many open files"))
		s, err := m.CreateSnapshot(ctx, p.ID, "s")
		if err != nil {
			t.Fatal(err)
		}
		c, err := m.fork(ctx, p.ID, "", "", nil, true)
		if err != nil {
			t.Fatal(err)
		}
		m.waitSnapSyncs(ctx)
		m.closeWatches()
		if x := onDisk(t, m, c.ID); !snapOf(m, s.ID).Unsynced || !x.HasSnapshot || x.SnapSynced {
			t.Fatalf("test proves nothing: %+v", x)
		}
		if rebooted {
			killAll(h)
			anotherBoot(t, m)
		}
		m2 := nextBoatd(t, m, h)
		m2.waitSnapSyncs(ctx)
		got, x := snapOf(m2, s.ID), onDisk(t, m2, c.ID)
		if got.HasMem == rebooted || got.Unsynced || exists(filepath.Join(m2.snapDir(s.ID), memFile)) == rebooted {
			t.Fatalf("rebooted=%t: %+v", rebooted, got)
		}
		if x.HasSnapshot == rebooted || x.SnapSynced == rebooted || hasMemory(m2, c.ID) == rebooted {
			t.Fatalf("rebooted=%t: %+v", rebooted, x)
		}
		want := map[bool]int{false: 1, true: 0}[rebooted]
		if _, err := m2.releaseCopy(ctx, c.ID, nil, false); err != nil {
			t.Fatal(err)
		}
		if loads, _ := h.loads(c.ID); loads != want {
			t.Fatalf("rebooted=%t: the copy: %d loads", rebooted, loads)
		}
		n, err := m2.Create(ctx, CreateReq{Team: "t", Snapshot: s.ID})
		if err != nil {
			t.Fatal(err)
		}
		if loads, _ := h.loads(n.ID); loads != want {
			t.Fatalf("rebooted=%t: from the snapshot: %d loads", rebooted, loads)
		}
	}
}

// A sync that did not come about is tried again by the ticker. One that the kernel failed is
// not: the next would only say that it has nothing left to write.
func TestFailedSyncs(t *testing.T) {
	ctx := context.Background()
	for _, kernel := range []bool{false, true} {
		m, h, p := runningVM(t, nil)
		err := errors.New("too many open files")
		if kernel {
			err = fmt.Errorf("%w: %w", errFsync, syscall.EIO)
		}
		unsynced(m, err)
		s, serr := m.CreateSnapshot(ctx, p.ID, "s")
		if _, err := m.Stop(ctx, p.ID, ""); err != nil || serr != nil {
			t.Fatal(err, serr)
		}
		m.waitSnapSyncs(ctx)
		m.mu.Lock()
		m.fsyncSnapFile = nil
		m.mu.Unlock()
		check := func(m *Manager) {
			t.Helper()
			m.tidy()
			m.waitSnapSyncs(ctx)
			if v, s := onDisk(t, m, p.ID), snapOf(m, s.ID); v.SnapSynced == kernel || s.Unsynced != kernel || !v.HasSnapshot || !s.HasMem {
				t.Fatalf("kernel=%t: %+v %+v", kernel, v, s)
			}
		}
		check(m)
		m.closeWatches()
		m2 := nextBoatd(t, m, h)
		check(m2)
		if kernel {
			failedSyncSpreads(t, m2, p.ID)
		}
	}
}

// failedSyncSpreads: what is made of memory whose fsync failed is no better, until a full dump
// replaces it.
func failedSyncSpreads(t *testing.T, m *Manager, id string) {
	t.Helper()
	ctx := context.Background()
	c, err := m.fork(ctx, id, "", "", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	s2, err := m.CreateSnapshot(ctx, id, "s2")
	if err != nil {
		t.Fatal(err)
	}
	m.waitSnapSyncs(ctx)
	if x := onDisk(t, m, c.ID); x.SnapSynced || !snapOf(m, s2.ID).Unsynced {
		t.Fatalf("%+v %+v", x, snapOf(m, s2.ID))
	}
	if v, err := m.Start(ctx, id, nil); err != nil || v.DiffOK {
		t.Fatalf("the next dump would build on it: %+v %v", v, err)
	}
	if _, err := m.Stop(ctx, id, ""); err != nil {
		t.Fatal(err)
	}
	m.waitSnapSyncs(ctx)
	if v := onDisk(t, m, id); !v.SnapSynced || v.SyncFailed {
		t.Fatalf("%+v", v)
	}
}

func TestShutdownWaitsForTheSyncOfASnapshot(t *testing.T) {
	m, _, p := runningVM(t, nil)
	started, release := make(chan struct{}, 8), make(chan struct{})
	m.mu.Lock()
	m.fsyncSnapFile = func(path string) (os.FileInfo, error) {
		if strings.HasPrefix(path, filepath.Join(m.cfg.StateDir, "snapshots")) {
			started <- struct{}{}
			<-release
		}
		return fsyncFileInfo(path)
	}
	m.mu.Unlock()
	s, err := m.CreateSnapshot(context.Background(), p.ID, "s")
	if err != nil {
		t.Fatal(err)
	}
	<-started
	done := make(chan struct{})
	go func() { m.stopAll(context.Background(), shutdownReason); close(done) }()
	eventually(t, "the VM to stop", func() bool { v, _ := m.get(p.ID); return v.State == Stopped })
	select {
	case <-done:
		t.Fatal("boatd would exit before the snapshot is on disk")
	default:
	}
	close(release)
	<-done
	if snapOf(m, s.ID).Unsynced {
		t.Fatal("not recorded")
	}
}

func TestHostBootIsNotedLater(t *testing.T) {
	m, _ := newTestManager(t, nil)
	anotherBoot(t, m)
	if m.tidy(); m.hostRebooted() {
		t.Fatal("the next boatd would take the host for rebooted")
	}
}

// Neither a mark nor a place for memory that ran: it must still not run twice.
func TestMemoryThatRanUnmarkedIsNotLoadedAgain(t *testing.T) {
	for _, removable := range []bool{true, false} {
		m, h, id := stoppedVM(t, func(c *Config) { c.UffdRestore = false })
		restore := noMark(t, m, id)
		m.rename = func(from, to string) error {
			if strings.HasPrefix(to, filepath.Join(m.vmDir(id), keptDir)) {
				return syscall.ENOSPC
			}
			return os.Rename(from, to)
		}
		h.nextLoads(func(f *fakeFC) {
			touchDisk(t, f)
			if !removable { // a directory in its place cannot be unlinked
				p := filepath.Join(f.root, stateLoading)
				os.Remove(p)
				os.MkdirAll(filepath.Join(p, "x"), 0o700)
			}
			diesUnanswered(f)
		})
		_, err := m.Start(context.Background(), id, nil)
		if err == nil || !strings.Contains(err.Error(), "not loaded again") || !strings.Contains(err.Error(), "was removed") || strings.Contains(err.Error(), "kept on the host") {
			t.Fatalf("start: %v", err)
		}
		restore()
		m.rename = nil
		os.RemoveAll(filepath.Join(m.root(id), stateLoading))
		keepsData(t, m, id)
		if loads, boots := h.loads(id); loads != 1 || boots != 2 {
			t.Fatalf("%d loads, %d boots", loads, boots)
		}
	}
}

// A load without a mark that dies without a trace is tried again, as any other.
func TestUnmarkedLoadIsRetried(t *testing.T) {
	m, h, id := stoppedVM(t, nil)
	noMark(t, m, id)
	h.nextLoads(diesUnanswered)
	keepsData(t, m, id)
	if loads, boots := h.loads(id); loads != 2 || boots != 1 || exists(filepath.Join(m.root(id), stateLoading)) || hasMemory(m, id) {
		t.Fatalf("%d loads, %d boots", loads, boots)
	}
}

// boatd dies around a load that it could not mark.
func TestBoatdKilledInAnUnmarkedLoad(t *testing.T) {
	for _, at := range []string{"unmarked", "load", "publish"} {
		for _, died := range []bool{false, true} {
			m, h, id := stoppedVM(t, nil)
			restore := noMark(t, m, id)
			killedAt(t, m, h, id, at)
			if hasMemory(m, id) {
				t.Fatalf("%s: a later start would find this state", at)
			}
			if died {
				killAll(h)
			}
			restore()
			m2 := nextBoatd(t, m, h)
			keepsData(t, m2, id)
			want := 1
			if at == "unmarked" {
				want = 0
			}
			if loads, _ := h.loads(id); loads != want {
				t.Fatalf("%s, died=%t: %d loads", at, died, loads)
			}
			noLeaks(t, m2, h)
		}
	}
}

// A pending dump that is put in place beside a torn mark of the run before it.
func TestPendingMemoryWithATornMark(t *testing.T) {
	m, h, id, on := notInstalled(t)
	if err := os.WriteFile(filepath.Join(m.vmDir(id), loadMark), []byte("12"), 0o600); err != nil {
		t.Fatal(err)
	}
	*on = false
	keepsData(t, m, id)
	if loads, boots := h.loads(id); loads != 1 || boots != 1 {
		t.Fatalf("%d loads, %d boots", loads, boots)
	}
}

func TestRefusedStopCodes(t *testing.T) {
	noResumeRetries(t)
	for _, paused := range []bool{false, true} {
		m, h, v := runningVM(t, nil)
		h.set(func() {
			if h.failSnap = 1; paused {
				h.failResume = 1
			}
		})
		var ae *apiErr
		_, err := m.Stop(context.Background(), v.ID, "")
		if want := map[bool]string{false: "memory_not_saved", true: "memory_not_saved_paused"}[paused]; !errors.As(err, &ae) || ae.code != 507 || ae.kind != want {
			t.Fatalf("paused=%t: %v", paused, err)
		}
	}
}
