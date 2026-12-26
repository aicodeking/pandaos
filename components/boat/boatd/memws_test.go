package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestMergeRanges(t *testing.T) {
	for _, c := range []struct {
		name       string
		in         []pageRange
		gap, limit int64
		want       []pageRange
	}{
		{"sorts and joins", []pageRange{{100, 10}, {0, 10}, {12, 8}}, 4, 1000, []pageRange{{0, 20}, {100, 10}}},
		{"contained", []pageRange{{0, 100}, {10, 5}}, 0, 1000, []pageRange{{0, 100}}},
		{"limit cuts a range", []pageRange{{0, 10}, {50, 10}}, 0, 15, []pageRange{{0, 10}, {50, 5}}},
		{"limit on a boundary", []pageRange{{0, 10}, {50, 10}}, 0, 10, []pageRange{{0, 10}}},
		{"hostile", []pageRange{{-5, 10}, {5, -1}, {1 << 62, 1 << 62}}, 0, 1000, []pageRange{}},
	} {
		if got := mergeRanges(c.in, c.gap, c.limit); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestWorkingSetFile(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	saveWS(a, []pageRange{{1 << 20, 4096}, {0, 4096}, {4096, 4096}, {1 << 20, 100}}, []pageRange{{4096, 8192}, {-1, 5}})
	copyWS(a, b)
	// First needed first, each page once, the last dump's pages at the end.
	if got, want := loadWS(b), []pageRange{{1 << 20, 4096}, {0, 12288}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	saveWS(a, readWS(a).Need, []pageRange{{0, wsMaxBytes}})
	if ws := readWS(a); len(ws.Dirty) != 1 || ws.Dirty[0][1] != wsMaxDirty {
		t.Fatalf("a big dump takes %v of the working set", ws.Dirty)
	}
	os.WriteFile(filepath.Join(a, wsFile), []byte("{torn"), 0o600)
	if loadWS(a) != nil {
		t.Fatal("a torn file is no working set")
	}
	copyWS(a, b) // nothing known: the copy must not keep a stale one
	if exists(filepath.Join(b, wsFile)) {
		t.Fatal("stale working set kept")
	}
}

// A restore reads its working set ahead; a cold boot does not, and neither outlives the
// memory it describes.
func TestRestorePrefetchesWorkingSet(t *testing.T) {
	m, _ := newTestManager(t, nil)
	got := make(chan []pageRange, 8)
	m.prefetchFn = func(_ *os.File, r []pageRange) { got <- r }
	ctx := context.Background()
	v, err := m.Create(ctx, CreateReq{Team: "t"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Stop(ctx, v.ID, ""); err != nil {
		t.Fatal(err)
	}
	want := []pageRange{{0, 4096}}
	saveWS(m.vmDir(v.ID), want, nil)
	if len(got) != 0 {
		t.Fatal("prefetch on a cold boot")
	}
	c, err := m.Fork(ctx, v.ID, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if r := <-got; !reflect.DeepEqual(r, want) || !reflect.DeepEqual(loadWS(m.vmDir(c.ID)), want) {
		t.Fatalf("fork prefetched %v, want %v", r, want)
	}
	if _, err := m.Start(ctx, v.ID, nil); err != nil {
		t.Fatal(err)
	}
	if r := <-got; !reflect.DeepEqual(r, want) {
		t.Fatalf("resume prefetched %v, want %v", r, want)
	}
}
