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
