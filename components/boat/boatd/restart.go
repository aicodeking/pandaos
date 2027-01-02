package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"time"
)

// ---- what a restart leaves of saved memory ----
//
// One rule for the memory of stopped and interrupted VMs, prepared copies and snapshots:
//
//   - it may have run (its state is marked as loaded): it is never loaded again;
//   - only boatd went down: the files are as they were. They are kept, and synced again;
//   - the host went down: only what was recorded as synced is as it was. The rest goes.
//
// A guest that lives and has no saved memory runs on: see runsOn.

type memoryFate int

const (
	keepMemory memoryFate = iota
	asideMemory
	dropMemory
)

func fateOf(ran, synced, rebooted bool) memoryFate {
	switch {
	case ran:
		return asideMemory
	case rebooted && !synced:
		return dropMemory
	}
	return keepMemory
}

const (
	errHostDown = "the host went down before the vm's saved memory was on disk: it is not used, and the next start boots from the disk"
	errStopCut  = "boatd ended during a stop, and the vm's memory was not saved: the programs that were running are lost, and the next start boots from the disk"
)

// memoryAfterRestart applies the rule to the files of v, whose VMM is gone, and returns v with
// what its record has to say about them.
func (m *Manager) memoryAfterRestart(v VM, rebooted bool) (VM, error) {
	root, was := m.root(v.ID), v
	pending := m.pendingDump(v)
	marked := exists(filepath.Join(root, vmstate))
	unmarked := !marked && exists(filepath.Join(root, stateLoading))
	v.HasSnapshot, v.SnapSynced, v.SnapPending = false, false, false
	if !pending {
		if err := os.Remove(filepath.Join(root, snapState)); err != nil && !os.IsNotExist(err) {
			log.Printf("%s: %v", v.ID, err)
		}
	}
	if !pending && !marked && !unmarked || !exists(filepath.Join(root, memFile)) {
		return v, nil
	}
	// The load mark of a copy's first start is not synced: after a host crash nothing tells
	// whether it ran.
	synced := was.HasSnapshot && was.SnapSynced && !was.SnapPending && !pending && (was.State != Forking || was.PendingCopy) && m.namesState(was)
	switch fateOf(!pending && (unmarked || m.mayHaveRun(v.ID)), synced, rebooted) {
	case asideMemory:
		m.setAside(v.ID)
		v.Error = m.mayHaveRunText(v.ID)
	case dropMemory:
		log.Printf("%s: %s", v.ID, errHostDown)
		if v.State != Error || v.Error == "" { // else it says why the VM failed
			v.Error = errHostDown
		}
		return v, m.removeMemory(root)
	default:
		// A stop that was cut short has put it there; a copy that was is incomplete.
		cut := was.State.active() && !was.PendingCopy
		v.SnapPending = pending
		v.HasSnapshot = !pending && (was.HasSnapshot || was.SnapPending || cut)
		v.SnapSynced = v.HasSnapshot && synced
		if was.SnapPending && !pending { // boatd ended after the rename
			v.Error = ""
		}
	}
	return v, nil
}

// namesState: the record of v is about the vmstate that is there. A full disk may have kept
// every record since from being written, also that of a later stop. The mtime alone names it:
// it survives a restore from a backup, an inode number does not.
func (m *Manager) namesState(v VM) bool {
	if v.SyncedState == 0 {
		return true
	}
	st, err := os.Lstat(filepath.Join(m.root(v.ID), vmstate))
	return err == nil && st.ModTime().UnixNano() == v.SyncedState
}

// pendingDump: v's record says that a stop saved memory and could not put it in place, and
// it is there.
func (m *Manager) pendingDump(v VM) bool {
	root := m.root(v.ID)
	return v.SnapPending && exists(filepath.Join(root, snapState)) && exists(filepath.Join(root, memFile))
}

// runsOn: the guest of the live VMM of v goes on. A VM whose guest has not taken its own
// identity yet (NeedIdentity) is never adopted: it still carries its template or parent's SSH
// host keys and machine-id, and has not received its env. A stop that saved its memory, or a
// pending one, has paused it for good: to resume it would make that memory stale. Any other
// stop that boatd did not finish has not happened: perhaps it was refused, and the disk was
// too full to record that. In every other state the VM was still on its way up.
func (m *Manager) runsOn(v VM, rebooted bool) bool {
	if v.NeedIdentity || (v.State != Running && v.State != Stopping) {
		return false
	}
	return rebooted || !m.savedByStop(v.ID) && !m.pendingDump(v)
}

// powerOffWait: a stop without a snapshot asks the guest to shut down and waits 30 s for it.
const powerOffWait = 40 * time.Second

// adopt takes over the live VMM of v, whose guest runs on.
func (m *Manager) adopt(v VM, rebooted bool) (VM, error) {
	v = m.dropCutDump(v)
	if rebooted { // so host-boot is missing or old: no telling whether this state was loaded, and the guest runs on now
		if err := m.dropLoaded(v.ID); err != nil {
			log.Printf("%s: drop vmstate: %v (tried again once its guest answers)", v.ID, err)
		}
	}
	shutdown := v.State == Stopping && v.ShutdownStop
	if v.State == Stopping {
		log.Printf("%s: its stop was not finished: the VM runs on", v.ID)
	}
	diffOK := v.DiffOK && m.hasBase(v)
	if v.State == Stopping || v.DiffOK != diffOK {
		var err error
		if v, err = m.update(v.ID, "boatd restart", func(x *VM) {
			x.State, x.SnapPending, x.ShutdownStop, x.DiffOK = Running, false, false, diffOK
		}); err != nil {
			return v, err
		}
	}
	done := m.procs.Adopt(v.PID, v.ID)
	m.mu.Lock()
	m.dones[v.ID] = done
	m.mu.Unlock()
	go m.settle(v, done)
	for _, p := range l2Pins(m.cfg, v) { // a VM started by a boatd without them
		if err := m.run("", p[0], p[1:]...); err != nil {
			log.Printf("%s: %v", v.ID, err)
		}
	}
	t0 := time.Now()
	go func() {
		// boatd's shutdown may have told this guest to shut down, too: then it is not back yet.
		if m.watch(v.ID, v.PID, done) && shutdown && time.Since(t0) < powerOffWait {
			if _, err := m.Start(context.Background(), v.ID, nil); err != nil {
				log.Printf("%s: resume after boatd's shutdown: %v", v.ID, err)
			}
		}
	}()
	return v, nil
}

// tidy tries again what a full or failing disk kept from being recorded: which boot of the
// host this is, and that saved memory is on disk.
func (m *Manager) tidy() {
	m.noteHostBoot()
	m.mu.Lock()
	var vms []string
	var snaps []Snapshot
	for id, v := range m.vms {
		if v.HasSnapshot && (!v.State.active() || v.PendingCopy) {
			vms = append(vms, id)
		}
	}
	for _, s := range m.snaps {
		snaps = append(snaps, s)
	}
	m.mu.Unlock()
	for _, id := range vms {
		m.startSyncSnapshot(id)
	}
	for _, s := range snaps {
		m.startSyncSaved(s.ID)
	}
}
