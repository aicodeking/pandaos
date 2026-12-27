package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
)

// A stop renames the saved state (snapState) to vmstate once the VMM is dead. If that fails,
// mem and snapState stay where they are and the record says SnapPending: the stop returns the
// error, and the next start tries the rename again before it loads anything. That memory never
// ran: SnapPending is only set after the VMM's death and goes with the next VMM's start.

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
		err = fmt.Errorf("the vm's memory was saved but not put in place: %w (the next start tries again; a start with fresh_boot discards it)", err)
		log.Printf("%s: %v", id, err)
		return err
	}
	return nil
}

// settlePending puts such memory in place for a fork or a snapshot of the stopped VM v. If it
// cannot, they fail: a copy without the memory would look like one of a VM that had none.
func (m *Manager) settlePending(v VM) (VM, error) {
	if !v.SnapPending {
		return v, nil
	}
	if err := m.installState(v.ID); err != nil {
		return v, err
	}
	root := m.root(v.ID)
	nv, err := m.update(v.ID, "", func(x *VM) {
		x.HasSnapshot = exists(filepath.Join(root, vmstate)) && exists(filepath.Join(root, memFile))
		x.SnapPending, x.SnapSynced, x.Error = false, false, ""
	})
	if err != nil {
		return v, err
	}
	m.startSyncSnapshot(v.ID)
	return nv, nil
}

// dropPending gives up such memory after the host went down: nobody had synced it.
func (m *Manager) dropPending(v VM) (VM, error) {
	const why = "the host went down before the vm's saved memory was on disk: it is not used, and the next start boots from the disk"
	log.Printf("%s: %s", v.ID, why)
	if err := m.removeMemory(m.root(v.ID)); err != nil {
		return v, err
	}
	return m.update(v.ID, "", func(x *VM) { x.SnapPending, x.Error = false, why })
}
