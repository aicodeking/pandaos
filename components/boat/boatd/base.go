package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
)

// ---- which running VMs may be dumped as a diff after a boatd restart ----
//
// A diff is right only on top of the last dump that is in place, and every dump, also one that
// fails, may clear Firecracker's dirty bitmap. The record says so (DiffOK), but a full disk may
// have kept that from being written. So while root/mem and the bitmap of a running VMM belong
// together there is a file that names that VMM in runDir, a tmpfs: it needs no room on the state
// disk, outlives boatd, and is gone when the host reboots, like the VMM. It is removed before
// each dump and written once the new memory is in place. If it is missing for any reason, the
// next dump is a full one: right in any case, but it writes all of the VM's RAM.

func (m *Manager) basePath(id string) string { return filepath.Join(m.cfg.RunDir, "base", id) }

func (m *Manager) noteBase(id string, pid int) {
	p := m.basePath(id)
	err := os.MkdirAll(filepath.Dir(p), 0o700)
	if err == nil {
		err = os.WriteFile(p, []byte(strconv.Itoa(pid)+"\n"), 0o600)
	}
	if err != nil {
		log.Printf("%s: %v (after a boatd restart its next dump is a full one)", id, err)
	}
}

func (m *Manager) dropBase(id string) error {
	if err := os.Remove(m.basePath(id)); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("the vm's old memory cannot be marked as outdated: %w", err)
	}
	return nil
}

func (m *Manager) hasBase(v VM) bool {
	b, err := os.ReadFile(m.basePath(v.ID))
	return err == nil && string(b) == strconv.Itoa(v.PID)+"\n"
}
