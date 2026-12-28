package main

import (
	"encoding/binary"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// ---- pager (uffdRestore) ----
//
// A restored guest's first steps touch some 12000 pages of its memory file, and each one
// costs a fault that looks the page up in the page cache, and often a second one that
// copies it. With uffdRestore Firecracker maps anonymous memory instead and hands its
// faults to a process of ours, the pager: it copies the recorded working set (memws.go)
// in bulk while the VMM starts, then serves the pages nobody foresaw. It copies most of what
// a guest reads later write-protected, so that the next dump need not write it (keepClean).
//
// The guest cannot run without its pager, so the two live and die together. The pager
// runs in the VM's cgroup (its memory counts there, and it outlives boatd as the VMM
// does), as the VM's uid, with nothing but the VM's own memory file, in an empty root and
// without capabilities (lockUp). Unlike the VMM it has no seccomp filter. A guest that took
// over its VMM can hang or kill its pager, and so itself, and gains nothing from it. The pager
// exits with the VMM. If it dies first, boatd kills the VMM: the VM is then stopped, as after a VMM
// crash, not hung. A restore whose pager does not start maps the file as before.

const (
	pagerArg  = "-pager"    // re-executes boatd as a pager
	pagerSock = "uffd.sock" // in the jail root: Firecracker connects to it
	pagerPID  = "pager.pid" // in the VM's dir, outside the jail
	pagerLog  = "pager.log" // beside it: the offset of every page that faulted, 8 bytes each
	pagerLogs = 64 << 10    // entries at most
	pagerWait = 2 * time.Second
	pagerJail = "pager-jail" // in runDir: the empty dir that is every pager's root
	pagerSaid = 8            // its last lines in firecracker.log that boatd repeats

	pagerCluster = 64 << 10 // copied around a fault
	pagerSays    = "pager:" // starts its line in firecracker.log
)

var errNothingToPage = errors.New("no working set and no hot layers: the file is mapped")

// startPager starts the pager of v's VMM and reports whether the restore can use it.
//
// Without a recorded working set and without hot layers the pager has nothing to copy
// ahead, and serving each fault through it can cost more than the kernel's own fault on the
// mapped file (an untrusted create from a snapshot of a cold-booted VM: 0.82x of main on
// Intel, though 1.55x on an AMD host; docs/benchmarks.md). The file is mapped then; the next dump records the working set from the file's page cache
// (touchedRanges), as without uffdRestore. The warm template's recording run is the one
// exception: its pager logs each fault (recordWarmWS).
func (m *Manager) startPager(v VM, root string, uid, gid, vmm int) bool {
	if !m.cfg.UffdRestore {
		return false
	}
	ws := loadWS(m.vmDir(v.ID))
	recording := len(ws) == 0 && v.Team == warmTeam
	cluster := pagerCluster
	if recording { // recordWarmWS: every page faults on its own
		cluster = wsPage
	}
	var pid int
	var err error
	m.withHotLayers(filepath.Join(root, memFile), func(layers []*memLayer) {
		if len(ws) == 0 && len(layers) == 0 && !recording {
			err = errNothingToPage
			return
		}
		pid, err = m.procs.StartPager(v, root, ws, layers, cluster, uid, gid, vmm)
	})
	if err == errNothingToPage {
		log.Printf("%s: no pager: %v", v.ID, err)
		return false
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(m.vmDir(v.ID), pagerPID), []byte(strconv.Itoa(pid)), 0o600)
		if err != nil {
			m.procs.Kill(pid)
		}
	}
	if err != nil {
		log.Printf("%s: no pager, the restore maps its memory file: %v", v.ID, err)
		return false
	}
	go m.watchPager(v.ID, vmm, m.procs.Adopt(pid, v.ID))
	return true
}

// pagerOf is the recorded pager of a VM's VMM; 0: it has none.
func (m *Manager) pagerOf(id string) int {
	b, err := os.ReadFile(filepath.Join(m.vmDir(id), pagerPID))
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return max(pid, 0)
}

// pagerFaults lists what the current run of a VM faulted in, in order: from each fault to
// the end of its block of around bytes. The pager wrote it with the VM's uid: a hint like
// any working set.
func (m *Manager) pagerFaults(id string, around int64) []pageRange {
	f, err := os.OpenFile(filepath.Join(m.vmDir(id), pagerLog), os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, 8*pagerLogs))
	out := make([]pageRange, 0, len(b)/8)
	for ; len(b) >= 8; b = b[8:] {
		at := int64(binary.NativeEndian.Uint64(b) & (1<<62 - 1))
		out = append(out, pageRange{at, around - at%around})
	}
	return out
}

// watchPager kills the VMM when its pager ends first.
func (m *Manager) watchPager(id string, vmm int, done <-chan struct{}) {
	select {
	case <-done:
	case <-m.watchStop:
		return
	}
	if m.procs.Alive(vmm, id) {
		log.Printf("%s: the pager died; killing firecracker pid %d, which cannot run without it; its log ends: %q", id, vmm, tailOf(filepath.Join(m.vmDir(id), "firecracker.log"), 600))
		// Before the kill, which wakes watch: it records what whyEnded says.
		if _, err := m.update(id, "", func(x *VM) {
			if x.PID == vmm {
				x.Error = errPagerEnded
			}
		}); err != nil {
			log.Printf("%s: %v", id, err)
		}
		m.procs.Kill(vmm)
	}
}

const (
	programsLost  = ": the programs that were running in the vm are lost"
	errPagerEnded = "its memory pager ended, and firecracker cannot run without it" + programsLost
)

// vmmEnded reports whether the VM's VMM is gone for sure: Alive also says no when /proc
// cannot be read, and a stop must not drop the memory of a live guest.
func (m *Manager) vmmEnded(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return isClosed(m.dones[id])
}

// whyEnded says why a VMM that boatd did not stop has ended; "": its guest shut down. The
// log has the guest's console too, so a guest can choose this text, for its own VM only.
func (m *Manager) whyEnded(id string) string {
	said := tailOf(filepath.Join(m.vmDir(id), "firecracker.log"), 4096)
	if strings.Contains(said[max(strings.LastIndex(said, "Running Firecracker"), 0):], "Firecracker exiting successfully") {
		return ""
	}
	if v, _ := m.get(id); v.Error == errPagerEnded {
		return v.Error
	}
	if m.oomKills(id) > 0 { // since the VM was made, so maybe in an earlier run
		return "firecracker ended unexpectedly, perhaps out of memory" + programsLost
	}
	return "firecracker ended unexpectedly" + programsLost
}

func tailOf(path string, n int64) string {
	f, err := os.Open(path)
	if err != nil {
		return err.Error()
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil {
		f.Seek(max(st.Size()-n, 0), io.SeekStart)
	}
	b, _ := io.ReadAll(io.LimitReader(f, n))
	return string(b)
}

// adoptPager takes over the pager of the live VMM vmm after a boatd restart. false: the
// pager is dead, and so is the VMM now.
func (m *Manager) adoptPager(id string, vmm int) bool {
	pid := m.pagerOf(id)
	if pid == 0 {
		return true
	}
	if !m.procs.Alive(pid, id) {
		log.Printf("%s: the pager died while boatd was down; killing firecracker pid %d", id, vmm)
		m.procs.Kill(vmm)
		return false
	}
	go m.watchPager(id, vmm, m.procs.Adopt(pid, id))
	return true
}

// pagerLines are the pager's last lines in a VMM's log. The VMM writes there too, so
// they may be a guest's: few, short, and never logged unquoted.
func pagerLines(text string) (out []string) {
	const longest = 200
	for _, l := range strings.Split(text, "\n") {
		if _, said, ok := strings.Cut(l, pagerSays); ok {
			out = append(out, strings.TrimSpace(said[:min(len(said), longest)]))
		}
	}
	return out[max(len(out)-pagerSaid, 0):]
}

// reapPager waits for the pager of a dead VMM to be gone, so that the VM's cgroup is empty.
func (m *Manager) reapPager(id string) {
	pid := m.pagerOf(id)
	if pid == 0 {
		return
	}
	for _, said := range pagerLines(tailOf(filepath.Join(m.vmDir(id), "firecracker.log"), 64<<10)) {
		log.Printf("%s: pager %q", id, said)
	}
	deadline := time.Now().Add(pagerWait)
	for i := 0; m.procs.Alive(pid, id); i++ {
		m.procs.Kill(pid)
		if time.Now().After(deadline) {
			log.Printf("%s: pager %d did not exit after SIGKILL", id, pid)
			return
		}
		time.Sleep(procExitStep(i))
	}
	os.Remove(filepath.Join(m.vmDir(id), pagerPID))
}
