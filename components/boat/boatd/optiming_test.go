package main

import (
	"bytes"
	"context"
	"errors"
	"log"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) lines(prefix string) (out []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range strings.Split(s.b.String(), "\n") {
		if i := strings.Index(l, prefix); i >= 0 {
			out = append(out, l[i:])
		}
	}
	return out
}

func captureTimingLog(t *testing.T) *syncBuf {
	t.Helper()
	old, buf := log.Writer(), &syncBuf{}
	log.SetOutput(buf)
	t.Cleanup(func() { log.SetOutput(old) })
	return buf
}

func TestOpTimingOneLinePerOperation(t *testing.T) {
	m, _ := newTestManager(t, nil)
	buf := captureTimingLog(t)
	ctx := context.Background()
	v, err := m.Create(ctx, CreateReq{Team: "t"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = m.Fork(ctx, v.ID, "", "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err = m.Stop(ctx, v.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err = m.Start(ctx, v.ID, nil); err != nil {
		t.Fatal(err)
	}
	for op, stages := range map[string]string{
		"create": "alloc materialize fence vmnet vmm sock load agent identity",
		"fork":   "alloc freeze dump.pause dump.write freeze.disk freeze.resume freeze.install vmm load agent",
		"stop":   "dump.pause dump.write dump.install",
		"resume": "fence vmnet vmm sock load publish agent",
	} {
		got := buf.lines("op-timing op=" + op + " ")
		if len(got) != 1 {
			t.Fatalf("%s: %d timing lines: %q", op, len(got), got)
		}
		if !regexp.MustCompile(`^op-timing op=\S+ vm=vm-\S+ ok=true total_us=\d+( [a-z_.]+_us=\d+)+$`).MatchString(got[0]) {
			t.Errorf("%s: malformed line %q", op, got[0])
		}
		for _, s := range strings.Fields(stages) {
			if !strings.Contains(got[0], " "+s+"_us=") {
				t.Errorf("%s: no stage %s in %q", op, s, got[0])
			}
		}
	}
}

func TestOpTimingNestedAndFailed(t *testing.T) {
	buf := captureTimingLog(t)
	ctx, end := startOp(context.Background(), "outer")
	inner, endInner := startOp(ctx, "inner")
	stage(inner, "x", time.Now())
	endInner("vm-1", nil)
	end("", errors.New("boom"))
	stage(context.Background(), "untimed", time.Now()) // no operation: nothing to record
	got := buf.lines("op-timing ")
	if len(got) != 1 || !strings.HasPrefix(got[0], "op-timing op=outer vm=- ok=false ") || !strings.Contains(got[0], " x_us=") {
		t.Fatalf("%q", got)
	}
}
