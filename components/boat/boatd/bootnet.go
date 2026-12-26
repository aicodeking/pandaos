package main

import (
	"context"
	"errors"
	"time"
)

// fenceAndWire loads the ruleset that covers v and builds its netns and tap, side by
// side. Both are done when it returns: the anti-spoof and quarantine rules are in force
// before v's VMM starts, so before its first frame.
func (m *Manager) fenceAndWire(ctx context.Context, v VM, uid, gid int, fence bool, t0 time.Time) error {
	var ferr error
	var fenced time.Duration
	done := make(chan struct{})
	go func() {
		defer close(done)
		if fence {
			ferr = m.syncNet()
		}
		fenced = time.Since(t0)
	}()
	werr := addVMNet(m.cfg, m.run, v, uid, gid) // cleans up after itself
	wired := time.Since(t0)
	<-done
	stageTook(ctx, "fence", fenced)
	stageTook(ctx, "vmnet", wired)
	if ferr != nil && werr == nil {
		delVMNet(m.run, v)
	}
	return errors.Join(ferr, werr)
}
