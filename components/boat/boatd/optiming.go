package main

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
)

// opTimer collects one lifecycle operation's stages for a single log line:
//
//	op-timing op=fork vm=vm-1 ok=true total_us=364000 alloc_us=900 dump.write_us=12000 ...
//
// Stages may overlap (some run in parallel), so they need not add up to the total.
// bench/boatbench/stages.py reads these lines.
type opTimer struct {
	op    string
	start time.Time

	mu     sync.Mutex
	stages []string

	at func(stage string) // test hook: an operation reached the end of this stage
}

type opTimerKey struct{}

// startOp begins an operation's timer unless ctx already carries one: a stage of a
// bigger operation then reports into that one, and end is a no-op.
func startOp(ctx context.Context, op string) (context.Context, func(id string, err error)) {
	if ctx.Value(opTimerKey{}) != nil {
		return ctx, func(string, error) {}
	}
	t := &opTimer{op: op, start: time.Now()}
	return context.WithValue(ctx, opTimerKey{}, t), func(id string, err error) { log.Print(t.line(id, err, time.Since(t.start))) }
}

// opGauge counts the operations somebody waits for.
type opGauge struct {
	mu     sync.Mutex
	active int
	last   time.Time // when one began or ended
}

func (g *opGauge) add(n int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.active += n
	g.last = time.Now()
}

// waitQuiet waits until no operation ran for the time quiet, at most maxWait. A build
// that starts beside one slows it by a third where both share a core, whatever its CPU
// weight. false: ctx ended.
func (g *opGauge) waitQuiet(ctx context.Context, quiet, maxWait time.Duration) bool {
	const poll = 20 * time.Millisecond
	for deadline := time.Now().Add(maxWait); ; {
		g.mu.Lock()
		wait := quiet - time.Since(g.last)
		if g.active > 0 {
			wait = max(wait, poll)
		}
		g.mu.Unlock()
		wait = min(wait, time.Until(deadline))
		if wait <= 0 {
			return ctx.Err() == nil
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(wait):
		}
	}
}

// startOp is startOp for an operation that somebody waits for.
func (m *Manager) startOp(ctx context.Context, op string) (context.Context, func(id string, err error)) {
	ctx, end := startOp(ctx, op)
	m.opsIn.add(1)
	return ctx, func(id string, err error) {
		m.opsIn.add(-1)
		end(id, err)
	}
}

// stage records how long a stage took since t0 and returns now, the next one's t0.
func stage(ctx context.Context, name string, t0 time.Time) time.Time {
	now := time.Now()
	stageTook(ctx, name, now.Sub(t0))
	return now
}

// stageTook records a stage that was timed elsewhere, e.g. beside another one.
func stageTook(ctx context.Context, name string, d time.Duration) {
	if t, ok := ctx.Value(opTimerKey{}).(*opTimer); ok {
		t.add(name, d)
		if t.at != nil {
			t.at(name)
		}
	}
}

func (t *opTimer) add(name string, d time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.stages = append(t.stages, fmt.Sprintf("%s_us=%d", name, d.Microseconds()))
}

func (t *opTimer) line(id string, err error, total time.Duration) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if id == "" {
		id = "-"
	}
	return fmt.Sprintf("op-timing op=%s vm=%s ok=%t total_us=%d %s", t.op, id, err == nil, total.Microseconds(), strings.Join(t.stages, " "))
}
