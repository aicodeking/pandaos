package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"time"
)

// ---- a create from a warm template that does not come up ----
//
// Firecracker may refuse a template's memory, or end right after it loaded it
// (KVM_EXIT_FAIL_ENTRY). The new VM has nothing to lose yet, so it boots once from a clean
// disk of its image: the same record, address and quota. A fork, a resume and a create from
// a user's snapshot have memory to lose and never come here.

// canBootCold: v is a user's create from a warm template that failed with err before its
// guest answered, and the client still waits.
func canBootCold(ctx context.Context, v VM, p createPlan, err error) bool {
	if !p.restore || p.sameTeam || v.Spare || v.Team == warmTeam || ctx.Err() != nil {
		return false
	}
	var refused *fcRefused
	var ended *resumeErr
	return errors.As(err, &refused) || errors.As(err, &ended) && ended.died || errors.Is(err, errTemplateGone)
}

// errTemplateGone: a create next to this one failed and deleted the template.
var errTemplateGone = errors.New("the warm template is gone")

func templateErr(p createPlan, err error) error {
	if !p.sameTeam && errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: %w", errTemplateGone, err)
	}
	return err
}

// bootColdInstead boots v, whose restore from the template p.src failed with cause. The
// caller holds v's lock. If that fails too, the error has both reasons.
func (m *Manager) bootColdInstead(ctx context.Context, v VM, p createPlan, cause error, syncNet bool) (VM, error) {
	var re *resumeErr
	if errors.As(cause, &re) {
		cause = re.err // its text is about a memory that a user could start again
	}
	log.Printf("%s: create from the warm template failed, booting it from its disk instead: %v; its log ends: %q",
		v.ID, cause, tailOf(filepath.Join(m.vmDir(v.ID), "firecracker.log"), 600))
	if !errors.Is(cause, errTemplateGone) {
		m.evictWarm(p.src, p.srcInfo) // maybe from another Firecracker or kernel: the next create boots cold
	}
	defer m.bootIO()()
	t := time.Now()
	err := m.cleanForColdBoot(v)
	if err == nil {
		stage(ctx, "clean", t)
		v, err = m.bringUp(ctx, v, p.env, false, syncNet)
	}
	if err != nil {
		return VM{}, &coldBootErr{fmt.Errorf("%w (cold boot, after the create from the warm template failed: %v)", err, cause)}
	}
	return v, nil
}

// cleanForColdBoot takes away all that v has from the template, whose guest may have written
// to the disk. v counts as being created meanwhile: a boatd that starts after a crash must not
// take the half-made disk for a VM's.
func (m *Manager) cleanForColdBoot(v VM) error {
	now, err := m.update(v.ID, "", func(x *VM) { x.State, x.HasSnapshot, x.SnapPending, x.ExpiresAt = Creating, false, false, nil })
	if err != nil {
		return err
	}
	if now.PID > 0 && m.procs.Alive(now.PID, v.ID) {
		return errors.New("its first VMM does not exit")
	}
	if err := errors.Join(m.removeMemory(m.root(v.ID)), m.dropKept(v.ID)); err != nil {
		return err
	}
	for _, f := range []string{filepath.Join(m.vmDir(v.ID), loadMark), filepath.Join(m.root(v.ID), diskFile), filepath.Join(m.root(v.ID), kernFile)} {
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	saveWS(m.vmDir(v.ID), nil, nil)
	_, err = m.materialize(v, m.imageDir(v.Image), false, true)
	return err
}

// coldBootErr: neither the template nor the disk brought the new VM up. Nobody has its ID.
type coldBootErr struct{ err error }

func (e *coldBootErr) Error() string { return e.err.Error() }
func (e *coldBootErr) Unwrap() error { return e.err }
