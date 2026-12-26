package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"syscall"
)

const (
	prSetDumpable   = 4
	prSetNoNewPrivs = 38
	prGetNoNewPrivs = 39
)

// startNoNewPrivs starts cmd with no_new_privs, which a child has from the thread that
// forks it. That thread keeps it for good, so no other goroutine gets it: it ends with
// this one (the main thread stays, unused).
func startNoNewPrivs(cmd *exec.Cmd) error {
	started := make(chan error)
	go func() {
		runtime.LockOSThread() // and never unlocked
		if _, _, e := syscall.Syscall6(syscall.SYS_PRCTL, prSetNoNewPrivs, 1, 0, 0, 0, 0); e != 0 {
			started <- fmt.Errorf("no_new_privs: %w", e)
			return
		}
		started <- cmd.Start()
	}()
	return <-started
}

// lockUp gives this process, which boatd started as root in new PID, network and IPC
// namespaces, no more than a jailed VMM has: an empty dir as its root, the VM's ids, no
// capabilities and no way to get any (see startNoNewPrivs). Every thread is changed (the Go runtime started
// some). Unlike the VMM it has no seccomp filter.
func lockUp(dir string, uid, gid int) error {
	if uid <= 0 || gid <= 0 {
		return fmt.Errorf("uid %d gid %d", uid, gid)
	}
	if err := errors.Join(syscall.Chroot(dir), os.Chdir("/")); err != nil {
		return err
	}
	if err := errors.Join(syscall.Setgroups(nil), syscall.Setresgid(gid, gid, gid), syscall.Setresuid(uid, uid, uid)); err != nil {
		return err
	}
	if on, _, e := syscall.Syscall6(syscall.SYS_PRCTL, prGetNoNewPrivs, 0, 0, 0, 0, 0); e != 0 || on != 1 {
		return fmt.Errorf("no_new_privs is %d: %w", on, e)
	}
	// No core dump of guest memory, and nobody but root may trace it.
	if _, _, e := syscall.Syscall(syscall.SYS_PRCTL, prSetDumpable, 0, 0); e != 0 {
		return fmt.Errorf("dumpable: %w", e)
	}
	return nil
}
