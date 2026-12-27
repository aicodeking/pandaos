package main

import (
	"bytes"
	"context"
	"math/rand"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

const hotUnit = 64 << 10 // a multiple of every page and block size in use

// mergeRandom writes a sparse diff with a few random units and merges it onto root/mem.
func mergeRandom(t *testing.T, m *Manager, v VM, rnd *rand.Rand) string {
	t.Helper()
	diff, stage, mem := filepath.Join(m.root(v.ID), snapDiff), filepath.Join(m.vmDir(v.ID), memStage), filepath.Join(m.root(v.ID), memFile)
	f, err := os.Create(diff)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(int64(v.MemMiB) << 20); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		b := make([]byte, hotUnit) // a page the guest zeroed is data as well
		if i > 3 {
			rnd.Read(b)
		}
		if _, err := f.WriteAt(b, rnd.Int63n(int64(v.MemMiB)<<20/hotUnit)*hotUnit); err != nil {
			t.Fatal(err)
		}
	}
	f.Close()
	if err := m.mergeDiff(v, diff, stage, false, false); err != nil {
		t.Fatal(err)
	}
	os.Remove(diff)
	if err := replaceMem(stage, mem); err != nil {
		t.Fatal(err)
	}
	return mem
}

func layersOf(m *Manager, path string) (out []*memLayer) {
	m.withHotLayers(path, func(l []*memLayer) { out = l })
	return out
}

// hotVM is a VM whose root/mem is a random file, on a manager that keeps layers.
func hotVM(t *testing.T, rnd *rand.Rand) (*Manager, VM) {
	t.Helper()
	m, _ := newTestManager(t, func(c *Config) { c.UffdRestore = true })
	v := VM{ID: "vm-hot", Team: "t", MemMiB: 4}
	if err := os.MkdirAll(m.root(v.ID), 0o700); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, v.MemMiB<<20)
	rnd.Read(b)
	if err := os.WriteFile(filepath.Join(m.root(v.ID), memFile), b, 0o600); err != nil {
		t.Fatal(err)
	}
	return m, v
}

// The layers of a merged file are the file, byte for byte, however often it was merged.
func TestHotLayersAreTheMergedFile(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	m, v := hotVM(t, rnd)
	deepest := 0
	for n := 1; n <= 2*hotMemDepth; n++ {
		mem := mergeRandom(t, m, v, rnd)
		want, err := os.ReadFile(mem)
		if err != nil {
			t.Fatal(err)
		}
		layers := layersOf(m, mem)
		deepest = max(deepest, len(layers))
		if len(layers) < 2 || len(layers) > hotMemDepth {
			t.Fatalf("merge %d: %d layers", n, len(layers))
		}
		got := make([]byte, len(want))
		for _, l := range layers {
			for _, r := range l.ranges {
				if _, err := l.f.ReadAt(got[r[0]:r[0]+r[1]], r[0]); err != nil {
					t.Fatal(err)
				}
			}
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("merge %d: the layers differ from the merged file", n)
		}
	}
	if deepest != hotMemDepth || len(m.hot.files) != hotMemFiles {
		t.Fatalf("deepest %d, %d files kept", deepest, len(m.hot.files))
	}
}

func TestHotLayersEndWithTheirFile(t *testing.T) {
	rnd := rand.New(rand.NewSource(2))
	m, v := hotVM(t, rnd)
	first := mergeRandom(t, m, v, rnd)
	old := layersOf(m, first)
	mem := mergeRandom(t, m, v, rnd)
	link, clone := filepath.Join(m.vmDir(v.ID), "link"), filepath.Join(m.vmDir(v.ID), "clone")
	if err := os.Link(mem, link); err != nil {
		t.Fatal(err)
	}
	if err := cloneFile(mem, clone, "auto"); err != nil {
		t.Fatal(err)
	}
	if len(layersOf(m, link)) != 3 || layersOf(m, clone) != nil {
		t.Fatal("a link within the team shares the layers, a clone for another team must not")
	}
	m.hot.mu.Lock()
	for k, f := range m.hot.files { // the first file goes, the second still needs its layers
		if len(f.layers) == 2 {
			m.hot.dropLocked(k)
		}
	}
	m.hot.mu.Unlock()
	if _, err := old[1].f.Stat(); err != nil {
		t.Fatalf("closed a layer in use: %v", err)
	}
	m.hot.expire(time.Now().Add(-time.Hour))
	if layersOf(m, mem) == nil {
		t.Fatal("expired too early")
	}
	last := layersOf(m, mem)
	if err := m.removeVMDir(v.ID); err != nil {
		t.Fatal(err)
	}
	if layersOf(m, link) != nil || len(m.hot.files) != 0 {
		t.Fatal("layers of a deleted VM are kept")
	}
	for i, l := range last {
		if _, err := l.f.Stat(); err == nil {
			t.Fatalf("layer %d was left open", i)
		}
	}
}

func TestLayersThatDoNotFitAreNotKept(t *testing.T) {
	page := int64(os.Getpagesize())
	base := &memLayer{nil, []pageRange{{0, 1 << 40}}}
	for name, c := range map[string]struct {
		r    []pageRange
		want bool
	}{
		"fits":      {[]pageRange{{page, page}}, true},
		"unaligned": {[]pageRange{{page, page - 1}}, false},
		"large":     {[]pageRange{{0, hotMemBytes + page}}, false},
		"scattered": {make([]pageRange, hotMemParts), false},
	} {
		if got := layersFit([]*memLayer{base, {nil, c.r}}); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// A resume right after a stop reads from the layers; without uffdRestore none are kept.
func TestResumeAndForkUseTheHotLayers(t *testing.T) {
	m, h, v := pagedVM(t)
	h.dumpPad = make([]byte, hotUnit-len("mem"))
	if _, err := m.Stop(context.Background(), v.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Start(context.Background(), v.ID, nil); err != nil {
		t.Fatal(err)
	}
	given := func() int {
		h.mu.Lock()
		defer h.mu.Unlock()
		return len(h.pagerLayers)
	}
	resume := given()
	if _, err := m.Fork(context.Background(), v.ID, "", "", nil); err != nil {
		t.Fatal(err)
	}
	if fork := given(); resume < 2 || fork <= resume {
		t.Fatalf("the resume's pager got %d layers, the fork's %d", resume, fork)
	}
	m.cfg.UffdRestore = false
	m.hot.dropVM(v.ID)
	if _, err := m.Stop(context.Background(), v.ID, ""); err != nil {
		t.Fatal(err)
	}
	if len(m.hot.files) != 0 {
		t.Fatal("layers kept without uffdRestore")
	}
}

// A deleted VM's file gives its space back only once nothing has it open. On a full disk the
// delete needs that space for its own marker.
func TestDeleteOnAFullDiskLetsGoOfTheLayers(t *testing.T) {
	m, _, v := pagedVM(t)
	rnd := rand.New(rand.NewSource(4))
	v.MemMiB = 4
	os.Remove(filepath.Join(m.root(v.ID), memFile)) // sealed
	if err := os.WriteFile(filepath.Join(m.root(v.ID), memFile), make([]byte, v.MemMiB<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	mergeRandom(t, m, v, rnd)
	if len(m.hot.files) == 0 {
		t.Fatal("no layers to start with")
	}
	m.tombstoneWriteFile = func(string, []byte, os.FileMode) error { return syscall.ENOSPC }
	open := -1
	m.syncFSFn = func(string) error { open = len(m.hot.files); return nil }
	if _, err := m.Delete(context.Background(), v.ID); err != nil {
		t.Fatal(err)
	}
	if open != 0 {
		t.Fatalf("%d memory files were open when the space was to come back", open)
	}
}

// The merge uses the clone made during the dump, does without one that failed, and a
// failed dump leaves nothing of it behind.
func TestMergeUsesTheEarlyClone(t *testing.T) {
	m, h, v := pagedVM(t)
	m.cloneEarly = true
	stage := filepath.Join(m.vmDir(v.ID), memStage)
	h.dumpPad = make([]byte, hotUnit-len("mem"))
	v = resumed(t, m, v.ID)
	b, err := os.ReadFile(filepath.Join(m.root(v.ID), memFile))
	if err != nil || len(b) != v.MemMiB<<20 || !bytes.HasPrefix(b, []byte("mem")) {
		t.Fatalf("merged %d bytes: %v", len(b), err)
	}
	if len(m.memClones) != 0 || exists(stage) {
		t.Fatal("the clone was not used up")
	}

	rnd := rand.New(rand.NewSource(4))
	base := filepath.Join(m.root(v.ID), memFile)
	m.cloneAhead(v)
	if !m.clonedAhead(v.ID) || m.clonedAhead(v.ID) {
		t.Fatal("one clone, once")
	}
	if a, _ := os.ReadFile(stage); !bytes.Equal(a, b) {
		t.Fatal("the clone differs from its base")
	}
	os.Remove(stage)
	if got, err := os.ReadFile(mergeRandom(t, m, v, rnd)); err != nil || bytes.Equal(got, b) {
		t.Fatalf("nothing merged over a clone that nobody took: %v", err)
	}
	if err := os.Remove(base); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(base, 0o700); err != nil { // not a file: the clone fails
		t.Fatal(err)
	}
	m.cloneAhead(v)
	if m.clonedAhead(v.ID) {
		t.Fatal("a failed clone counts as one")
	}
	os.Remove(base)
	if err := os.WriteFile(base, b, 0o600); err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	h.failSnap = 1
	h.mu.Unlock()
	if _, err := m.Stop(context.Background(), v.ID, ""); err == nil {
		t.Fatal("the dump did not fail")
	}
	if len(m.memClones) != 0 || exists(stage) {
		t.Fatal("a failed dump left its clone")
	}
}
