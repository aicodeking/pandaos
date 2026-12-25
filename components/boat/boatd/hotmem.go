package main

import (
	"log"
	"os"
	"sync"
	"syscall"
	"time"
)

// ---- hot memory layers (uffdRestore) ----
//
// A merged memory file is a new inode: none of it is in the page cache, and a restore
// read its ~110 MiB working set back from the disk (0.7 s of a resume), though all of it
// was in memory a moment ago, as pages of the files it was merged from: the base, which
// the last run read, and the diff that Firecracker just wrote. So those files stay open
// for a while, with the ranges the merge took from each, and the pager reads from them.
//
// The layers are only a faster way to read the same bytes. Their key is the inode of the
// merged file, which an open descriptor keeps from being reused. Hard links share it:
// they stay within a team (copyMem). A clone for another team is a new inode and never
// matches. After hotMemFor, or a boatd restart, the merged file is read as before.

const (
	hotMemFor   = 2 * time.Minute
	hotMemFiles = 8         // merged files at most: they pin deleted files' disk space
	hotMemDepth = 6         // layers of one file at most
	hotMemBytes = 256 << 20 // of diffs per merged file
	hotMemParts = 16 << 10  // ranges per merged file: each is a mapping of the pager (max_map_count)
)

// memLayer is a file that gave a merged memory file the content of ranges, at the same
// offsets. Layers are listed bottom first: a later one covers the earlier ones.
type memLayer struct {
	f      *os.File
	ranges []pageRange
}

type memKey struct{ dev, ino uint64 }

type hotFile struct {
	vm     string
	mem    *os.File
	layers []*memLayer
	since  time.Time
}

type hotMem struct {
	mu    sync.Mutex
	files map[memKey]*hotFile
}

func fileKey(f *os.File) (memKey, int64, error) {
	st, err := f.Stat()
	if err != nil {
		return memKey{}, 0, err
	}
	s := st.Sys().(*syscall.Stat_t)
	return memKey{uint64(s.Dev), uint64(s.Ino)}, st.Size(), nil
}

// keepHot remembers that dst is base with diff's ranges copied over it. Best effort.
func (m *Manager) keepHot(vm, base, diff, dst string, ranges []pageRange) {
	if !m.cfg.UffdRestore {
		return
	}
	var fs []*os.File
	for _, p := range []string{base, diff, dst} {
		f, err := openJail(p, os.O_RDONLY)
		if err != nil {
			log.Printf("%s: memory layers: %v", vm, err)
			break
		}
		fs = append(fs, f)
	}
	if len(fs) < 3 || !m.hot.add(vm, fs[0], fs[1], fs[2], ranges) {
		for _, f := range fs {
			f.Close()
		}
		return
	}
	time.AfterFunc(hotMemFor, func() { m.hot.expire(time.Now().Add(-hotMemFor)) })
}

// add takes over the files if it returns true.
func (h *hotMem) add(vm string, base, diff, dst *os.File, ranges []pageRange) bool {
	baseKey, size, err1 := fileKey(base)
	key, _, err2 := fileKey(dst)
	if err1 != nil || err2 != nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	layers := []*memLayer{{base, []pageRange{{0, size}}}}
	below := h.files[baseKey]
	if below != nil && len(below.layers) < hotMemDepth {
		layers = below.layers[:len(below.layers):len(below.layers)]
	}
	layers = append(layers, &memLayer{diff, ranges})
	if !layersFit(layers) {
		return false
	}
	if layers[0].f != base {
		base.Close()
	}
	if h.files == nil {
		h.files = map[memKey]*hotFile{}
	}
	h.files[key] = &hotFile{vm, dst, layers, time.Now()}
	for len(h.files) > hotMemFiles {
		var oldest memKey
		for k, f := range h.files {
			if o := h.files[oldest]; o == nil || f.since.Before(o.since) {
				oldest = k
			}
		}
		h.dropLocked(oldest)
	}
	return true
}

func layersFit(layers []*memLayer) bool {
	parts, bytes, page := 0, int64(0), int64(os.Getpagesize())
	for i, l := range layers {
		parts += len(l.ranges)
		for _, r := range l.ranges {
			if (r[0]|r[1])%page != 0 {
				return false
			}
			if i > 0 {
				bytes += r[1]
			}
		}
	}
	return parts <= hotMemParts && bytes <= hotMemBytes
}

// dropLocked forgets a merged file and closes the layers that no other one uses.
func (h *hotMem) dropLocked(k memKey) {
	f := h.files[k]
	delete(h.files, k)
	used := map[*memLayer]bool{}
	for _, o := range h.files {
		for _, l := range o.layers {
			used[l] = true
		}
	}
	for _, l := range f.layers {
		if !used[l] {
			l.f.Close()
		}
	}
	f.mem.Close()
}

func (h *hotMem) dropIf(drop func(*hotFile) bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for k, f := range h.files {
		if drop(f) {
			h.dropLocked(k)
		}
	}
}

func (h *hotMem) expire(before time.Time) {
	h.dropIf(func(f *hotFile) bool { return !f.since.After(before) })
}

func (h *hotMem) dropVM(id string) { h.dropIf(func(f *hotFile) bool { return f.vm == id }) }

// withHotLayers calls use with the layers of the memory file at path, or nil. The lock is
// held meanwhile: a descriptor closed while a pager inherits it could be another file's.
func (m *Manager) withHotLayers(path string, use func([]*memLayer)) {
	var k memKey
	f, err := openJail(path, os.O_RDONLY)
	if err == nil {
		defer f.Close()
		k, _, err = fileKey(f)
	}
	m.hot.mu.Lock()
	defer m.hot.mu.Unlock()
	if h := m.hot.files[k]; err == nil && h != nil && m.cfg.UffdRestore {
		use(h.layers)
		return
	}
	use(nil)
}
