package main

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"path/filepath"
)

// A stop renames the saved state (snapState) to vmstate while its guest is still paused. That
// rename is what makes the dump the VM's memory: it takes no space, so it works on most disks
// too full for vm.json, and nothing resumes the guest after it. A vmstate that no VMM was told
// to load (mayHaveRun) is therefore whole and current, whatever vm.json says (savedByStop).
//
// If the rename fails, the stop fails and the guest goes on. A TTL and boatd's shutdown cannot
// leave it running: there mem and snapState stay where they are, the record says SnapPending
// and the stop returns the error. The next start, fork or snapshot tries the rename again
// before it loads or copies anything. SnapPending is true only while the state is not in place:
// placePending clears it, before any VMM can load that memory.

// placeSaved puts a stop's complete dump in place. ends: the stop ends the VM in any case, so
// a rename that fails is not an error but pending, which the stop reports once it is done.
func (m *Manager) placeSaved(id string, ends bool) (pending, err error) {
	if err = m.dropLoaded(id); err == nil {
		err = m.installState(id)
	}
	if err == nil || !ends {
		return nil, err
	}
	pending = tryAgain(err)
	_, uerr := m.update(id, "", func(x *VM) { x.SnapPending = true }) // boatd may end before the stop does
	m.mu.Lock()
	unrecorded := uerr != nil || m.dirty[id]
	m.mu.Unlock()
	if unrecorded {
		pending = fmt.Errorf("%w; the disk is too full to record this, so that memory is lost if boatd restarts before there is room", pending)
	}
	return pending, nil
}

// dropLoaded forgets the state that this run of the guest came from. A whole mark stays: it
// names no other state, and tells after a host crash that brings the old one back. One that a
// full disk or a crash cut short goes, or it would be taken to name the next state too.
func (m *Manager) dropLoaded(id string) error {
	mark := filepath.Join(m.vmDir(id), loadMark)
	drop := []string{filepath.Join(m.root(id), vmstate)}
	if b, err := os.ReadFile(mark); err == nil && !bytes.HasSuffix(b, []byte("\n")) {
		drop = append(drop, mark)
	}
	for _, p := range drop {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("its state was not put in place: %w", err)
		}
	}
	return nil
}

// savedByStop: the VM has memory that a stop put in place and no VMM was told to load. Its guest
// has not run since, even if its VMM still lives. After a host crash nobody can say that.
func (m *Manager) savedByStop(id string) bool {
	root := m.root(id)
	return exists(filepath.Join(root, vmstate)) && exists(filepath.Join(root, memFile)) && !m.mayHaveRun(id)
}

func tryAgain(err error) error {
	return fmt.Errorf("the vm's memory was saved, but %w (the next start tries again; a start with fresh_boot discards it)", err)
}

// installState makes the state that a stop saved the VM's vmstate. Nothing to rename: done before.
func (m *Manager) installState(id string) error {
	from, to := filepath.Join(m.root(id), snapState), filepath.Join(m.root(id), vmstate)
	if !exists(from) {
		return nil
	}
	rename := m.rename
	if rename == nil {
		rename = os.Rename
	}
	if err := rename(from, to); err != nil {
		err = fmt.Errorf("its state was not put in place: %w", err)
		log.Printf("%s: %v", id, err)
		return err
	}
	return nil
}

// placePending puts such memory of v in place and records it. The caller holds v's lock.
func (m *Manager) placePending(v VM) (VM, error) {
	if !v.SnapPending {
		return v, nil
	}
	if err := m.installState(v.ID); err != nil {
		return v, tryAgain(err)
	}
	root := m.root(v.ID)
	return m.update(v.ID, "", func(x *VM) {
		x.HasSnapshot = exists(filepath.Join(root, vmstate)) && exists(filepath.Join(root, memFile))
		x.SnapPending, x.SnapSynced, x.Error = false, false, ""
	})
}

// settlePending is placePending for a fork or a snapshot of the stopped VM v. If it fails,
// they do: a copy without the memory would look like one of a VM that had none.
func (m *Manager) settlePending(v VM) (VM, error) {
	nv, err := m.placePending(v)
	if err == nil && v.SnapPending {
		m.startSyncSnapshot(v.ID)
	}
	return nv, err
}

// dropPending gives up such memory after the host went down: nobody had synced it.
func (m *Manager) dropPending(v VM) (VM, error) {
	const why = "the host went down before the vm's saved memory was on disk: it is not used, and the next start boots from the disk"
	log.Printf("%s: %s", v.ID, why)
	if err := m.removeMemory(m.root(v.ID)); err != nil {
		return v, err
	}
	return m.update(v.ID, "", func(x *VM) { x.HasSnapshot, x.SnapSynced, x.SnapPending, x.Error = false, false, false, why })
}
