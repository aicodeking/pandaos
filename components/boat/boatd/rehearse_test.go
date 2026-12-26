package main

import (
	"context"
	"slices"
	"testing"
)

// The template must hold the pages a create touches (rehearsed after the cache drop and
// before the snapshot), and a create must still reseed and set its own identity.
func TestWarmTemplateIsRehearsed(t *testing.T) {
	m, h := newTestManager(t, func(c *Config) { c.WarmPool = true })
	m.warmSettle = 0
	img, size := m.cfg.DefaultImage, m.cfg.DefaultSize
	if err := m.buildWarm(context.Background(), img, size); err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	builder := h.vms[h.next-1] // then one restore, to record the working set
	h.mu.Unlock()
	builder.mu.Lock()
	calls := slices.Clone(builder.calls)
	builder.mu.Unlock()
	drop, snap := slices.Index(calls, "agent sync"), slices.Index(calls, "PUT /snapshot/create")
	if drop < 0 || snap < drop {
		t.Fatalf("no cache drop before the snapshot: %q", calls)
	}
	between := calls[drop:snap]
	re, id := slices.Index(between, "agent reseed"), slices.Index(between, "agent set_identity")
	if re < 0 || id < re || !slices.Contains(between[id:], "agent exec") {
		t.Fatalf("identity not rehearsed between the cache drop and the snapshot: %q", between)
	}
	v, err := m.Create(context.Background(), CreateReq{Team: "t"})
	if err != nil {
		t.Fatal(err)
	}
	f := h.fcOf(t, m, v.ID)
	if !f.called("PUT /snapshot/load") || !f.called("agent reseed") || !f.called("agent set_identity") {
		t.Fatal("a warm create must still reseed and set its own identity")
	}
}
