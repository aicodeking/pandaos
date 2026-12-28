package main

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"
)

// A dump that fails may have cleared Firecracker's dirty bitmap: a later diff lacks those pages.
// If the disk was too full to record that, the next boatd must not build a diff on the old base.
func TestDumpAfterABoatdRestartIsFull(t *testing.T) {
	ctx := context.Background()
	for name, dump := range map[string]func(*Manager, string) error{
		"stop":     func(m *Manager, id string) error { _, err := m.Stop(ctx, id, ""); return err },
		"fork":     func(m *Manager, id string) error { _, err := m.Fork(ctx, id, "", "", nil); return err },
		"snapshot": func(m *Manager, id string) error { _, err := m.CreateSnapshot(ctx, id, "s"); return err },
	} {
		t.Run(name, func(t *testing.T) {
			m, h, v := runningVM(t, nil)
			if !onDisk(t, m, v.ID).DiffOK {
				t.Fatal("test proves nothing: no diff to begin with")
			}
			var full atomic.Bool
			fullDisk(m, &full)
			full.Store(name == "stop") // else it writes "stopping" first, and no such VM keeps its base
			h.set(func() { h.failSnap, h.onSnap = 1, func(*fakeFC) { full.Store(true) } })
			if err := dump(m, v.ID); err == nil {
				t.Fatal("the dump went through")
			}
			if !onDisk(t, m, v.ID).DiffOK {
				t.Fatal("test proves nothing: the failure was recorded")
			}
			m.closeWatches()
			h.set(func() { h.onSnap = nil })
			m2 := nextBoatd(t, m, h)
			if x, _ := m2.get(v.ID); x.State != Running || x.PID != v.PID {
				t.Fatalf("%+v", x)
			}
			if _, err := m2.Stop(ctx, v.ID, ""); err != nil {
				t.Fatal(err)
			}
			if !h.fc(v.PID).called("snapshot Full") {
				t.Fatal("the dump after the restart was a diff")
			}
		})
	}
}

// If no dump failed, a boatd restart costs no VM a full one. What does not name this VMM as the
// one whose base is in place says nothing.
func TestDumpAfterAQuietBoatdRestartIsADiff(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		diff    bool
		prepare func(m *Manager, v VM) error
	}{
		"booted":        {true, func(*Manager, VM) error { return nil }},
		"dumped before": {true, func(m *Manager, v VM) error { _, err := m.CreateSnapshot(ctx, v.ID, "s"); return err }},
		"resumed": {true, func(m *Manager, v VM) error {
			_, err := m.Stop(ctx, v.ID, "")
			if err == nil {
				_, err = m.Start(ctx, v.ID, nil)
			}
			return err
		}},
		"no file":     {false, func(m *Manager, v VM) error { return os.Remove(m.basePath(v.ID)) }},
		"another VMM": {false, func(m *Manager, v VM) error { m.noteBase(v.ID, v.PID+1); return nil }},
	} {
		t.Run(name, func(t *testing.T) {
			m, h, v := runningVM(t, nil)
			if err := tc.prepare(m, v); err != nil {
				t.Fatal(err)
			}
			v, _ = m.get(v.ID)
			m.closeWatches()
			m2 := nextBoatd(t, m, h)
			if x, _ := m2.get(v.ID); x.State != Running || x.PID != v.PID {
				t.Fatalf("%+v", x)
			}
			if _, err := m2.Stop(ctx, v.ID, ""); err != nil {
				t.Fatal(err)
			}
			if full := h.fc(v.PID).called("snapshot Full"); full == tc.diff {
				t.Fatalf("full dump: %t", full)
			}
		})
	}
}

// A dump whose start cannot be noted does not begin, and the VM runs on.
func TestNoDumpWhileTheOldBaseIsStillNamed(t *testing.T) {
	m, h, v := runningVM(t, nil)
	if err := os.Remove(m.basePath(v.ID)); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(m.basePath(v.ID), "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := m.CreateSnapshot(context.Background(), v.ID, "s"); err == nil {
		t.Fatal("a snapshot was taken")
	}
	if f := h.fc(v.PID); f.called("PUT /snapshot/create") || f.isPaused() {
		t.Fatal("the dump began, or the guest was left paused")
	}
	keepsData(t, m, v.ID)
}

// Only a stop by boatd's shutdown brings a VM back after a restart, and only once. What the
// user set stays.
func TestAdoptionKeepsTheUsersResumeOnBoot(t *testing.T) {
	ctx := context.Background()
	for _, set := range []bool{false, true} {
		for _, shutdown := range []bool{false, true} {
			m, h, v := runningVM(t, nil)
			if _, err := m.Patch(v.ID, PatchReq{ResumeOnBoot: &set}); err != nil {
				t.Fatal(err)
			}
			reason := ""
			if shutdown {
				reason = shutdownReason
			}
			there := make(chan struct{})
			go atStages(func(ctx context.Context) error {
				_, err := m.stopOpts(ctx, v.ID, reason, false, false, shutdown)
				return err
			}, func(_ int, name string) {
				if name == "dump.pause" {
					close(there)
					select {}
				}
			})
			<-there
			m.closeWatches()
			m2 := nextBoatd(t, m, h)
			if x := onDisk(t, m2, v.ID); x.State != Running || x.ResumeOnBoot != set || x.ShutdownStop {
				t.Fatalf("set %t, shutdown %t: adopted as %+v", set, shutdown, x)
			}
			eventually(t, "the guest to run", func() bool { return !h.fc(v.PID).isPaused() })
			if _, err := m2.Stop(ctx, v.ID, ""); err != nil {
				t.Fatal(err)
			}
			if x := onDisk(t, m2, v.ID); x.State != Stopped || x.ResumeOnBoot != set {
				t.Fatalf("set %t, shutdown %t: stopped as %+v", set, shutdown, x)
			}
		}
	}
}

// A record that says "synced" is about the memory it was written for, not about what a later
// stop saved while the disk was too full to record anything.
func TestOldSyncedRecordDoesNotVouchForNewerMemory(t *testing.T) {
	ctx := context.Background()
	for _, rebooted := range []bool{false, true} {
		m, h, id := stoppedVM(t, nil)
		m.syncSnapshot(id)
		if x := onDisk(t, m, id); !x.SnapSynced {
			t.Fatalf("%+v", x)
		}
		var full atomic.Bool
		fullDisk(m, &full)
		full.Store(true)
		if _, err := m.Start(ctx, id, nil); err != nil {
			t.Fatal(err)
		}
		unsynced(m, syscall.EMFILE)
		if _, err := m.Stop(ctx, id, ""); err != nil {
			t.Fatal(err)
		}
		m.waitSnapSyncs(ctx)
		if x := onDisk(t, m, id); x.State != Stopped || !x.SnapSynced || !hasMemory(m, id) {
			t.Fatalf("test proves nothing: %+v", x)
		}
		m.closeWatches()
		if rebooted {
			killAll(h)
			anotherBoot(t, m)
		}
		m2 := nextBoatd(t, m, h)
		m2.waitSnapSyncs(ctx)
		x := onDisk(t, m2, id)
		if x.HasSnapshot == rebooted || exists(filepath.Join(m2.root(id), vmstate)) == rebooted || x.SnapSynced == rebooted {
			t.Fatalf("rebooted %t: %+v", rebooted, x)
		}
	}
}

// Records from before the name was kept still count: an update must not cost anyone's memory.
func TestSyncedRecordWithoutANameIsTrusted(t *testing.T) {
	m, h, id := stoppedVM(t, nil)
	m.syncSnapshot(id)
	if _, err := m.update(id, "", func(x *VM) { x.SyncedState = 0 }); err != nil {
		t.Fatal(err)
	}
	m.closeWatches()
	anotherBoot(t, m)
	if x := onDisk(t, nextBoatd(t, m, h), id); !x.HasSnapshot || !x.SnapSynced {
		t.Fatalf("%+v", x)
	}
}
