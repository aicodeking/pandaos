package main

import (
	"context"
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
	b, err := os.ReadFile(filepath.Join(m.root(v.ID), filepath.Base(m.cfg.Firecracker)+".pid"))
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 || !m.procs.Alive(pid, v.ID) { // Alive also rules out a reused pid
		return 0
	}
	return pid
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

// unpauseTry bounds one try of unpause; unpauseWait is the pause between tries.
var unpauseTry, unpauseWait = 30 * time.Second, 5 * time.Second

// unpause resumes an adopted VM that the last boatd may have left paused for a dump. A
// running VM ignores it. A Firecracker that is still writing that dump answers nothing
// until it is done, which can take longer than a try, so unpause tries until the VM runs.
// It gives up when done says the VMM is gone (the caller holds the VM's lock, which watch
// needs to record the exit) or boatd stops. Each adopted VM has its own: others recover meanwhile.
func (m *Manager) unpause(v VM, done <-chan struct{}) {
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
	fc := newFC(filepath.Join(m.root(v.ID), apiSock))
	for try := 1; ; try++ {
		tctx, tcancel := context.WithTimeout(ctx, unpauseTry)
		err := resumeAfterSnapshot(tctx, fc)
		tcancel()
		if err == nil || ctx.Err() != nil {
			return
		}
		log.Printf("%s: resume after a boatd restart, try %d: %v (tried again while its VMM lives)", v.ID, try, err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(unpauseWait):
		}
	}
}
