package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// C1: multi-VM adopt must lock m.mu when writing m.dones[v.ID] so a concurrent
// ShutdownStop resume goroutine calling bootWithSync does not race m.dones.
type adoptRaceProcs struct {
	*fakeHost
	killOnAdopt map[string]bool
	started     chan struct{}
	once        sync.Once
}

func (p *adoptRaceProcs) Adopt(pid int, id string) <-chan struct{} {
	ch := p.fakeHost.Adopt(pid, id)
	if p.killOnAdopt[id] {
		// Kill immediately so the ShutdownStop watcher triggers m.Start -> bootWithSync
		// while reconcile is still adopting the remaining VMs.
		p.fakeHost.Kill(pid)
	}
	return ch
}

func (p *adoptRaceProcs) Start(v VM, root string, uid, gid int) (int, <-chan struct{}, error) {
	p.once.Do(func() { close(p.started) })
	return p.fakeHost.Start(v, root, uid, gid)
}

func TestR21C1MultiVMAdoptDonesRace(t *testing.T) {
	m, h := newTestManager(t, func(c *Config) {
		c.Teams = map[string]TeamPolicy{"t": {MaxVMs: 12, MaxTotalVMs: 12, MaxVCPU: 32, MaxMemMiB: 16384}}
		c.HostMemMiB = 32768
		c.HostCPUs = 32
	})
	var vms []VM
	for i := range 6 {
		v := mustCreate(t, m, CreateReq{Team: "t", Name: fmt.Sprintf("v-%d", i)})
		vms = append(vms, v)
	}
	killOnAdopt := map[string]bool{}
	for _, v := range vms[:3] {
		killOnAdopt[v.ID] = true
		if _, err := m.update(v.ID, "", func(x *VM) {
			x.State, x.ShutdownStop = Stopping, true
		}); err != nil {
			t.Fatal(err)
		}
	}
	m.closeWatches()

	rp := &adoptRaceProcs{
		fakeHost:    h,
		killOnAdopt: killOnAdopt,
		started:     make(chan struct{}),
	}
	m2, err := newManager(m.cfg, h.run, rp)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m2.closeWatches)

	select {
	case <-rp.started:
	case <-time.After(10 * time.Second):
		t.Fatal("ShutdownStop watcher never triggered concurrent Start")
	}
	for _, v := range vms {
		eventually(t, "vm "+v.ID+" running", func() bool {
			x, err := m2.get(v.ID)
			return err == nil && x.State == Running
		})
	}
}

// C2: boatd crashing at "publish" (warm create) or "take" (warm spare) while
// NeedIdentity==true and Env is set must NOT adopt the uninitialized VM as
// Running/SSHPolicyReady and must never set ResumeOnBoot=true.
func TestR21C2CrashWithNeedIdentityNeverAdoptsOrResumesOnBoot(t *testing.T) {
	for _, mode := range []string{"publish", "take"} {
		for _, vmmLives := range []bool{true, false} {
			name := fmt.Sprintf("%s/vmmLives=%t", mode, vmmLives)
			t.Run(name, func(t *testing.T) {
				var m *Manager
				var h *fakeHost
				mod := func(c *Config) {
					c.StandaloneSSH = true
					c.ResumeCrashed = true
				}
				if mode == "publish" {
					m, h, _ = withTemplate(t, mod)
				} else {
					m, h, _ = spareManager(t, mod)
				}

				crashed := make(chan struct{})
				go atStages(func(ctx context.Context) error {
					_, err := m.Create(ctx, CreateReq{Team: "t", Env: map[string]string{"SECRET": "s1"}})
					return err
				}, func(_ int, stageName string) {
					if stageName == mode {
						close(crashed)
						select {}
					}
				})
				select {
				case <-crashed:
				case <-time.After(10 * time.Second):
					t.Fatalf("never reached stage %s", mode)
				}
				m.closeWatches()

				// Identify the VM being created/taken.
				var target VM
				for _, v := range m.list("t") {
					if !v.Spare {
						target = v
						break
					}
				}
				if target.ID == "" {
					t.Fatal("target VM not found")
				}
				if !target.NeedIdentity || target.State != Running {
					t.Fatalf("test proves nothing: target=%+v", target)
				}
				if !vmmLives {
					killAll(h)
				}

				m2 := nextBoatd(t, m, h)
				x, err := m2.get(target.ID)
				if err != nil {
					t.Fatal(err)
				}
				if x.State == Running || x.SSHPolicyReady || x.ResumeOnBoot {
					t.Fatalf("uninitialized VM adopted or marked ResumeOnBoot: %+v", x)
				}
				if x.State != Error || !x.NeedIdentity {
					t.Fatalf("expected State=Error NeedIdentity=true, got %+v", x)
				}
				if h.Alive(target.PID, target.ID) {
					t.Fatalf("uninitialized VMM pid %d was left alive", target.PID)
				}
			})
		}
	}
}

// C3: stateLoading (vmstate.loading) is cleaned up by settleAdopted, dropLoaded,
// non-snapshot stopOpts, and deleteVM ENOSPC reclaim (plus snapState/snapDiff/memNew).
func TestR21C3StateLoadingHandledEverywhere(t *testing.T) {
	t.Run("settleAdopted_and_exit", func(t *testing.T) {
		m, h, id := stoppedVM(t, nil)
		restore := noMark(t, m, id)
		killedAt(t, m, h, id, "publish")
		if !exists(filepath.Join(m.root(id), stateLoading)) {
			t.Fatal("test proves nothing: stateLoading missing before adopt")
		}
		restore()

		m2 := nextBoatd(t, m, h)
		eventually(t, "settleAdopted removes stateLoading", func() bool {
			return !exists(filepath.Join(m2.root(id), stateLoading))
		})
		v, _ := m2.get(id)
		h.Kill(v.PID)
		eventually(t, "watch records exit", func() bool {
			x, _ := m2.get(id)
			return x.State == Stopped
		})
		x, _ := m2.get(id)
		if strings.Contains(x.Error, "may already have run") {
			t.Fatalf("stale stateLoading falsely triggered setAside on later exit: %+v", x)
		}
	})

	t.Run("dropLoaded_and_stopOpts", func(t *testing.T) {
		m, _, v := runningVM(t, nil)
		p := filepath.Join(m.root(v.ID), stateLoading)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := m.dropLoaded(v.ID); err != nil {
			t.Fatal(err)
		}
		if exists(p) {
			t.Fatal("dropLoaded left stateLoading behind")
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := m.stop(context.Background(), v.ID, "api", true); err != nil {
			t.Fatal(err)
		}
		if exists(p) {
			t.Fatal("non-snapshot stop left stateLoading behind")
		}
	})

	t.Run("deleteVM_ENOSPC_reclaim", func(t *testing.T) {
		m, _, v := runningVM(t, nil)
		extra := []string{stateLoading, snapState, snapDiff, memNew}
		for _, f := range extra {
			if err := os.WriteFile(filepath.Join(m.root(v.ID), f), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		var attempts atomic.Int32
		m.tombstoneWriteFile = func(name string, data []byte, perm os.FileMode) error {
			if attempts.Add(1) == 1 {
				return syscall.ENOSPC
			}
			return os.WriteFile(name, data, perm)
		}
		checked := false
		m.syncFSFn = func(string) error {
			checked = true
			for _, f := range extra {
				if exists(filepath.Join(m.root(v.ID), f)) {
					t.Errorf("%s was not unlinked before ENOSPC tombstone retry", f)
				}
			}
			return nil
		}
		if _, err := m.Delete(context.Background(), v.ID); err != nil {
			t.Fatal(err)
		}
		if !checked {
			t.Fatal("ENOSPC reclaim path never ran")
		}
	})
}

// C4: fresh_boot removes snapState/vmstate/stateLoading/memFile and clears SnapPending
// BEFORE committing State=Starting, so a crash right after commit never replays pending RAM.
func TestR21C4FreshBootCrashNeverReplaysPendingMemory(t *testing.T) {
	m, h, id, _ := notInstalled(t)
	root := m.root(id)
	if !exists(filepath.Join(root, snapState)) || !exists(filepath.Join(root, memFile)) {
		t.Fatal("test proves nothing: pending snapshot files missing")
	}

	commitSeen := make(chan struct{})
	realSave := m.saveState
	m.saveState = func(dir string, v VM) error {
		if v.ID == id && v.State == Starting {
			if v.SnapPending || v.HasSnapshot || v.SnapSynced {
				t.Errorf("fresh_boot committed Starting with snapshot flags still set: %+v", v)
			}
			for _, f := range []string{snapState, vmstate, stateLoading, memFile} {
				if exists(filepath.Join(root, f)) {
					t.Errorf("fresh_boot committed Starting while %s still exists", f)
				}
			}
			if err := realSave(dir, v); err != nil {
				return err
			}
			close(commitSeen)
			select {} // simulate boatd crash right after committing Starting
		}
		return realSave(dir, v)
	}

	go m.startVM(context.Background(), id, nil, nil, true)
	select {
	case <-commitSeen:
	case <-time.After(10 * time.Second):
		t.Fatal("fresh_boot never committed Starting")
	}
	m.closeWatches()

	m2 := nextBoatd(t, m, h)
	x, err := m2.get(id)
	if err != nil {
		t.Fatal(err)
	}
	if x.SnapPending || x.HasSnapshot {
		t.Fatalf("after crash reconcile, pending memory survived: %+v", x)
	}
	if _, err := m2.Start(context.Background(), id, nil); err != nil {
		t.Fatal(err)
	}
	if loads, boots := h.loads(id); loads != 0 || boots != 2 {
		t.Fatalf("replayed pending memory after fresh_boot crash: loads=%d boots=%d", loads, boots)
	}
}

func TestR21C4ReleaseCopyFreshBootClearsSnapPending(t *testing.T) {
	m, _, p := runningVM(t, nil)
	ctx := context.Background()
	c, err := m.fork(ctx, p.ID, "child", "t", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.update(c.ID, "", func(x *VM) { x.SnapPending = true }); err != nil {
		t.Fatal(err)
	}
	got, err := m.releaseCopy(ctx, c.ID, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if got.SnapPending || got.HasSnapshot {
		t.Fatalf("releaseCopy freshBoot kept snapshot flags: %+v", got)
	}
}

// C5 (boatd/pending.go): tryAgain text matches docs/boat.md ("next start, fork or snapshot").
func TestR21C5PendingTryAgainText(t *testing.T) {
	msg := tryAgain(errors.New("rename failed")).Error()
	if !strings.Contains(msg, "the next start, fork or snapshot tries again") {
		t.Fatalf("tryAgain text out of sync with docs/boat.md: %q", msg)
	}
}

func newTestReconcileManager(t *testing.T, cfg Config, h *fakeHost, mod func(*Manager)) *Manager {
	t.Helper()
	incarnation, err := sshNonce()
	if err != nil {
		t.Fatal(err)
	}
	m2 := &Manager{
		incarnation:          incarnation,
		cfg:                  cfg,
		run:                  h.run,
		procs:                h,
		ev:                   newBroker(),
		usage:                &ledger{path: filepath.Join(cfg.StateDir, "usage.jsonl")},
		now:                  func() time.Time { return time.Now().UTC() },
		vms:                  map[string]VM{},
		snaps:                map[string]Snapshot{},
		locks:                map[string]*sync.Mutex{},
		lockRefs:             map[string]int{},
		dones:                map[string]<-chan struct{}{},
		active:               map[string]time.Time{},
		freed:                map[int]time.Time{},
		reaping:              map[string]bool{},
		allocating:           map[string]VM{},
		reapSlots:            make(chan struct{}, reapParallel),
		dumpSlots:            make(chan struct{}, maxConcurrentDumps),
		memMaxRetries:        map[string]bool{},
		snapSyncs:            map[string]*snapSyncCall{},
		ctState:              map[string]uint8{},
		ctDirtyGen:           map[string]uint64{},
		dirty:                map[string]bool{},
		warming:              map[string]bool{},
		imagesReady:          make(chan struct{}),
		watchStop:            make(chan struct{}),
		spares:               newSparePool(),
		statfs:               statfs,
		saveState:            saveVMState,
		reservedSnaps:        map[string]int{},
		reservedBytes:        map[string]int64{},
		publishedReady:       map[string]string{},
		publishedQuarantined: map[string]string{},
		publishedSSHPaused:   map[string]string{},
		dynQuarantined:       map[string]VM{},
		dynSSHPaused:         map[string]VM{},
	}
	close(m2.imagesReady)
	if mod != nil {
		mod(m2)
	}
	t.Cleanup(m2.closeWatches)
	return m2
}

// C6: single-VM EDQUOT or removeMemory error in reconcile() must not abort startup
// or prevent adopting healthy live VMs.
func TestR21C6ReconcileIsolatesPerVMAndSnapshotErrors(t *testing.T) {
	t.Run("pending_copy_EDQUOT_does_not_block_live_VM_adoption", func(t *testing.T) {
		m, h, healthy := runningVM(t, nil)
		ctx := context.Background()
		pendingBad, err := m.fork(ctx, healthy.ID, "badcopy", "t", nil, true)
		if err != nil {
			t.Fatal(err)
		}
		m.closeWatches()

		m2 := newTestReconcileManager(t, m.cfg, h, func(m2 *Manager) {
			m2.saveState = func(dir string, v VM) error {
				if v.ID == pendingBad.ID {
					return syscall.EDQUOT
				}
				return saveVMState(dir, v)
			}
		})

		if err := m2.reconcile(); err != nil {
			t.Fatalf("reconcile aborted on single PendingCopy EDQUOT: %v", err)
		}
		gotHealthy, err := m2.get(healthy.ID)
		if err != nil || gotHealthy.State != Running || gotHealthy.PID != healthy.PID {
			t.Fatalf("healthy VM not adopted: %+v %v", gotHealthy, err)
		}
		gotBad, err := m2.get(pendingBad.ID)
		if err != nil || gotBad.State != Error || !gotBad.PendingCopy {
			t.Fatalf("bad PendingCopy not isolated to Error: %+v %v", gotBad, err)
		}
		m2.mu.Lock()
		isDirty := m2.dirty[pendingBad.ID]
		m2.mu.Unlock()
		if !isDirty {
			t.Fatal("bad PendingCopy not marked dirty for retry")
		}
	})

	t.Run("removeMemory_error_does_not_abort_other_VMs", func(t *testing.T) {
		m, h, badID := stoppedVM(t, nil)
		good := mustCreate(t, m, CreateReq{Team: "t", Name: "good"})
		if _, err := m.Stop(context.Background(), good.ID, ""); err != nil {
			t.Fatal(err)
		}
		m.waitSnapSyncs(context.Background())
		if _, err := m.update(badID, "", func(x *VM) { x.SnapSynced = false }); err != nil {
			t.Fatal(err)
		}
		m.closeWatches()
		anotherBoot(t, m)

		m2 := newTestReconcileManager(t, m.cfg, h, func(m2 *Manager) {
			m2.removeFile = func(p string) error {
				if strings.Contains(p, badID) {
					return syscall.EIO
				}
				return os.Remove(p)
			}
		})

		if err := m2.reconcile(); err != nil {
			t.Fatalf("reconcile aborted on single VM removeMemory error: %v", err)
		}
		gotBad, _ := m2.get(badID)
		if gotBad.State != Error || gotBad.HasSnapshot {
			t.Fatalf("bad stopped VM not marked Error without snapshot: %+v", gotBad)
		}
		gotGood, _ := m2.get(good.ID)
		if gotGood.State != Stopped || !gotGood.HasSnapshot {
			t.Fatalf("good stopped VM was not reconciled: %+v", gotGood)
		}
	})
}

// C7: overlapping startSyncSnapshot calls must be tracked inside m.snapSyncs so
// waitSnapSyncs/stopAll waits until the replacement snapshot finishes fsyncing.
func TestR21C7OverlappingStartSyncSnapshotTrackedByWaitSnapSyncs(t *testing.T) {
	m, _, v := runningVM(t, nil)
	ctx := context.Background()

	sync1Entered := make(chan struct{})
	releaseSync1 := make(chan struct{})
	sync2Entered := make(chan struct{})
	releaseSync2 := make(chan struct{})
	var memCalls atomic.Int32

	m.mu.Lock()
	m.fsyncSnapFile = func(path string) (os.FileInfo, error) {
		info, err := fsyncFileInfo(path) // capture the file's inode before blocking, as f.Sync() does
		if filepath.Base(path) == memFile {
			switch memCalls.Add(1) {
			case 1:
				close(sync1Entered)
				<-releaseSync1
			case 2:
				close(sync2Entered)
				<-releaseSync2
			}
		}
		return info, err
	}
	m.mu.Unlock()

	// Stop 1 starts sync #1 and blocks inside fsyncSnapFile.
	if _, err := m.Stop(ctx, v.ID, "api"); err != nil {
		t.Fatal(err)
	}
	<-sync1Entered

	// Start + Stop 2 while sync #1 is still in flight queues a resync on the tracked call.
	if _, err := m.Start(ctx, v.ID, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Stop(ctx, v.ID, "api"); err != nil {
		t.Fatal(err)
	}

	waited := make(chan struct{})
	go func() {
		m.waitSnapSyncs(ctx)
		close(waited)
	}()

	// Let sync #1 complete; sync #2 must start before waitSnapSyncs returns.
	close(releaseSync1)
	select {
	case <-sync2Entered:
	case <-time.After(10 * time.Second):
		t.Fatal("replacement snapshot sync #2 never started")
	}
	select {
	case <-waited:
		t.Fatal("waitSnapSyncs returned before queued replacement snapshot finished fsyncing")
	default:
	}

	close(releaseSync2)
	select {
	case <-waited:
	case <-time.After(10 * time.Second):
		t.Fatal("waitSnapSyncs never returned after sync #2 finished")
	}
	if got := onDisk(t, m, v.ID); !got.SnapSynced || got.SyncFailed {
		t.Fatalf("replacement snapshot not synced: %+v", got)
	}
}

// C8: settleAfterDump errFsync must propagate across shared hard-linked mem inodes
// to concurrent syncSaved (SyncFailed=true) and direct Fork children (DiffOK=false, dropBase).
func TestR21C8SettleAfterDumpErrFsyncPropagatesToSharedInodes(t *testing.T) {
	t.Run("snapshot_syncSaved_sees_errFsync", func(t *testing.T) {
		m, _, v := runningVM(t, nil)
		ctx := context.Background()

		// Simulate kernel clearing dirty pages after first EIO so a raw second fsync would return nil.
		var memCalls atomic.Int32
		m.mu.Lock()
		m.fsyncSnapFile = func(path string) (os.FileInfo, error) {
			if filepath.Base(path) == memFile && memCalls.Add(1) == 1 {
				st, _ := os.Lstat(path)
				return st, fmt.Errorf("%w: %w", errFsync, syscall.EIO)
			}
			return fsyncFileInfo(path)
		}
		m.mu.Unlock()

		s, err := m.CreateSnapshot(ctx, v.ID, "snap-eio")
		if err != nil {
			t.Fatal(err)
		}
		m.waitSnapSyncs(ctx)
		eventually(t, "parent DiffOK cleared", func() bool {
			pv, _ := m.get(v.ID)
			return !pv.DiffOK && !m.hasBase(pv)
		})
		gotSnap := snapOf(m, s.ID)
		if !gotSnap.SyncFailed || !gotSnap.Unsynced {
			t.Fatalf("snapshot sharing errFsync mem inode was not marked SyncFailed: %+v", gotSnap)
		}
		// A later tidy must not falsely clear SyncFailed.
		m.tidy()
		m.waitSnapSyncs(ctx)
		if got := snapOf(m, s.ID); !got.SyncFailed || !got.Unsynced {
			t.Fatalf("tidy cleared SyncFailed on errFsync inode: %+v", got)
		}
	})

	t.Run("direct_fork_child_loses_DiffOK_and_base", func(t *testing.T) {
		m, h, v := runningVM(t, nil)
		ctx := context.Background()

		settleEntered := make(chan struct{})
		releaseSettle := make(chan struct{})
		var once sync.Once

		m.mu.Lock()
		m.fsyncSnapFile = func(path string) (os.FileInfo, error) {
			if strings.Contains(path, v.ID) && filepath.Base(path) == memFile {
				once.Do(func() { close(settleEntered) })
				<-releaseSettle
				st, _ := os.Lstat(path)
				return st, fmt.Errorf("%w: %w", errFsync, syscall.EIO)
			}
			return fsyncFileInfo(path)
		}
		m.mu.Unlock()

		// Direct (non-pending) fork completes bootWithSync while settleAfterDump is blocked.
		c, err := m.Fork(ctx, v.ID, "child", "t", nil)
		if err != nil {
			t.Fatal(err)
		}
		select {
		case <-settleEntered:
		case <-time.After(10 * time.Second):
			t.Fatal("settleAfterDump never started fsync")
		}
		close(releaseSettle)

		eventually(t, "fork child tainted after settleAfterDump errFsync", func() bool {
			cv, _ := m.get(c.ID)
			return !cv.DiffOK && !m.hasBase(cv)
		})
		eventually(t, "parent tainted after settleAfterDump errFsync", func() bool {
			pv, _ := m.get(v.ID)
			return !pv.DiffOK && !m.hasBase(pv)
		})
		// Next stop on child must take a Full snapshot, not a Diff on the errFsync base.
		if _, err := m.Stop(ctx, c.ID, "api"); err != nil {
			t.Fatal(err)
		}
		if !h.fc(c.PID).called("snapshot Full") {
			t.Fatal("fork child took a Diff snapshot on top of an errFsync base")
		}
	})
}

// C9: stopOpts yields warm spares on 507 checkFloor; coldBootErr does not evict a
// newly rebuilt template; restart.go:62 never treats SnapPending as synced.
func TestR21C9HygieneFixes(t *testing.T) {
	t.Run("stopOpts_yields_spares_on_507_checkFloor", func(t *testing.T) {
		m, _, spare := spareManager(t, nil)
		v := mustCreate(t, m, CreateReq{Team: "other", Name: "real"})
		// Disk is below floor while the spare exists, and above floor once the spare is dropped.
		m.cfg.MinFreeGiB = 5
		m.statfs = func(string) (uint64, uint64, error) {
			if _, err := m.get(spare.ID); err == nil {
				return 1 << 30, 100 << 30, nil // below 5 GiB floor -> 507
			}
			return 50 << 30, 100 << 30, nil
		}
		got, err := m.Stop(context.Background(), v.ID, "api")
		if err != nil {
			t.Fatal(err)
		}
		if !got.HasSnapshot {
			t.Fatalf("stop fell back to cold shutdown instead of yielding spares: %+v", got)
		}
		if _, err := m.get(spare.ID); err == nil {
			t.Fatal("spare was not yielded")
		}
	})

	t.Run("coldBootErr_does_not_delete_newly_rebuilt_template", func(t *testing.T) {
		m, h, warm := withTemplate(t, nil)
		h.nextLoads(dies, dies)
		h.mu.Lock()
		h.failStart = h.starts + 3
		h.mu.Unlock()

		var rebuiltSentinel string
		err := atStages(func(ctx context.Context) error {
			_, err := m.Create(ctx, CreateReq{Team: "t"})
			return err
		}, func(_ int, name string) {
			if name == "clean" {
				// Simulate a fresh template rebuilt after bootColdInstead evicted the broken one.
				if exists(warm) {
					t.Errorf("bootColdInstead did not evict old template before clean")
				}
				if err := os.MkdirAll(warm, 0o700); err != nil {
					t.Errorf("recreate warm: %v", err)
				}
				rebuiltSentinel = filepath.Join(warm, "new-template")
				if err := os.WriteFile(rebuiltSentinel, []byte("fresh"), 0o600); err != nil {
					t.Errorf("write sentinel: %v", err)
				}
			}
		})
		if err == nil {
			t.Fatal("expected coldBootErr")
		}
		if rebuiltSentinel == "" || !exists(rebuiltSentinel) {
			t.Fatal("Create deleted the newly rebuilt warm template after coldBootErr")
		}
	})

	t.Run("restart_does_not_treat_SnapPending_as_synced", func(t *testing.T) {
		m, _, id, _ := notInstalled(t)
		root := m.root(id)
		// Put vmstate alongside stale SnapSynced=true and SnapPending=true (e.g. post-rename crash).
		if err := os.Rename(filepath.Join(root, snapState), filepath.Join(root, vmstate)); err != nil {
			t.Fatal(err)
		}
		v, err := m.update(id, "", func(x *VM) {
			x.HasSnapshot, x.SnapSynced, x.SnapPending, x.SyncedState = true, true, true, 0
		})
		if err != nil {
			t.Fatal(err)
		}
		nv, err := m.memoryAfterRestart(v, true)
		if err != nil {
			t.Fatal(err)
		}
		if nv.HasSnapshot || nv.SnapSynced || hasMemory(m, id) {
			t.Fatalf("SnapPending=true was treated as synced across reboot: %+v", nv)
		}
	})
}
