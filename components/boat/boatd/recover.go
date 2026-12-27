package main

import (
	"context"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// launchedPID is the live VMM of a VM whose record names none: boatd died after the
// jailer started Firecracker and before vm.json had its pid. The jailer's pid file does.
// ponytail: a jailer still on its way to writing that file is missed; it needs about
// 10 ms and a boatd restart takes longer.
func (m *Manager) launchedPID(v VM) int {
	pid := readPidFile(filepath.Join(m.root(v.ID), filepath.Base(m.cfg.Firecracker)+".pid"))
	if pid == 0 || !m.procs.Alive(pid, v.ID) { // Alive also rules out a reused pid
		return 0
	}
	return pid
}

// readPidFile reads a pid that the jailer wrote into a jail, where the VMM can replace it by
// anything. 0: no pid.
func readPidFile(path string) int {
	const longest = 32
	f, err := openJail(path, os.O_RDONLY)
	if err != nil {
		return 0
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, longest+1))
	if err != nil || len(b) > longest {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return max(pid, 0)
}

// dropCutDump cleans up after a boatd that died while it dumped the running VM v. The
// files are useless, and Firecracker's dirty bitmap went into them: a diff on top of
// root/mem would now miss those pages, so the next snapshot has to be a full one.
func (m *Manager) dropCutDump(v VM) VM {
	root := m.root(v.ID)
	for _, p := range []string{filepath.Join(root, snapState), filepath.Join(root, snapDiff),
		filepath.Join(root, memNew), filepath.Join(m.vmDir(v.ID), memStage)} {
		if _, err := os.Lstat(p); err == nil {
			log.Printf("%s: a snapshot was cut short; the next one is full", v.ID)
			return m.failSnapshot(v)
		}
	}
	return v
}

// unpauseTry bounds one try of unpause, which holds the VM's lock; unpauseWait is the pause
// between tries, when a stop or a delete gets through.
var unpauseTry, unpauseWait = 10 * time.Second, 20 * time.Second

// settle finishes the adoption of a running VM: the last boatd may have left it paused for a
// dump, on trial after a restore, and with its memory limits lifted. A Firecracker that is
// still writing that dump answers nothing until it is done, however long that takes, so
// settle asks until the VM runs, its VMM is gone (done) or boatd stops. It lets go of the VM's
// lock between tries: a Firecracker that never answers must not block a forced stop or a
// delete. Those end the VM; nothing here kills one for being slow.
func (m *Manager) settle(v VM, done <-chan struct{}) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-done:
		case <-m.watchStop:
		case <-ctx.Done():
		}
		cancel()
	}()
	for try := 1; !m.settleOnce(ctx, v, done, try); try++ {
		select {
		case <-ctx.Done(): // one more round, for what follows the unpause
		case <-time.After(unpauseWait):
		}
	}
}

// settleOnce is one try. true: settled, or no longer the VM that was adopted.
func (m *Manager) settleOnce(ctx context.Context, v VM, done <-chan struct{}, try int) bool {
	unlock := m.lock(v.ID)
	defer unlock()
	if cur, err := m.get(v.ID); err != nil || cur.PID != v.PID || cur.State != Running {
		return true
	}
	tctx, cancel := context.WithTimeout(ctx, unpauseTry)
	defer cancel()
	err := resumeAfterSnapshot(tctx, newFC(filepath.Join(m.root(v.ID), apiSock))) // a running VM ignores it
	if err != nil && ctx.Err() == nil {
		log.Printf("%s: resume after a boatd restart, try %d: %v (tried again while its VMM lives; stop with force ends it)", v.ID, try, err)
		return false
	}
	m.settleAdopted(v, done)
	if m.dumpGeneration(v.ID) == 0 { // a new dump owns its limits
		m.setMemLimits(v)
	}
	return true
}
