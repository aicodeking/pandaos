package main

import (
	"encoding/json"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"syscall"
)

// ---- working set of a memory file ----
//
// Every restore gets a memory file whose pages are not in the page cache: a reflink is
// a new inode, and so is the result of a diff merge. The guest's first steps then read
// it 4 KiB at a time, one fault after the other. boatd knows which pages those are:
// the ones the last run of the same memory touched. They are kept as offsets beside the
// memory file (wsFile, always outside the jail root) and read ahead in bulk while the
// VMM starts. It is a hint about clean, reclaimable page cache, never guest state: a
// missing or wrong one only costs time. The offsets never cross a team: a template's are
// recorded from a VM of warmTeam, a fork's and a snapshot's from its own team's VM.

const (
	wsFile     = "mem.ws"
	wsMaxBytes = 192 << 20 // read ahead per restore at most
	wsMaxFile  = 8 << 20   // bytes of a wsFile that are parsed at most
	wsMergeGap = 64 << 10  // ranges closer than this are one read
)

// pageRange is a byte range of a memory file: [offset, length].
type pageRange [2]int64

// mergeRanges sorts ranges, joins those at most gap apart and keeps limit bytes.
func mergeRanges(in []pageRange, gap, limit int64) []pageRange {
	s := slices.Clone(in)
	slices.SortFunc(s, func(a, b pageRange) int {
		switch {
		case a[0] < b[0]:
			return -1
		case a[0] > b[0]:
			return 1
		}
		return 0
	})
	out := make([]pageRange, 0, len(s))
	for _, r := range s {
		if r[0] < 0 || r[1] <= 0 || r[0] > (1<<62)-r[1] {
			continue
		}
		if n := len(out); n > 0 && r[0] <= out[n-1][0]+out[n-1][1]+gap {
			end := max(out[n-1][0]+out[n-1][1], r[0]+r[1])
			out[n-1] = pageRange{out[n-1][0], end - out[n-1][0]}
			continue
		}
		out = append(out, r)
	}
	var total int64
	for i, r := range out {
		if total+r[1] > limit {
			if rest := limit - total; rest > 0 {
				return append(out[:i:i], pageRange{r[0], rest})
			}
			return out[:i]
		}
		total += r[1]
	}
	return out
}

// dataRanges lists the data regions of an open file (SEEK_DATA/SEEK_HOLE).
func dataRanges(f *os.File) []pageRange {
	st, err := f.Stat()
	if err != nil {
		return nil
	}
	var out []pageRange
	for off := int64(0); off < st.Size(); {
		data, err := f.Seek(off, seekData)
		if err != nil {
			break // no data after off, or no hole support: nothing known
		}
		hole, err := f.Seek(data, seekHole)
		if err != nil || hole <= data {
			break
		}
		out = append(out, pageRange{data, hole - data})
		off = hole
	}
	return out
}

// touchedRanges: the pages of the memory file at path that are in the page cache, i.e.
// what the VM restored from it (and its readahead) has read. Holes are not looked at.
func touchedRanges(path string) []pageRange {
	f, err := openJail(path, os.O_RDONLY)
	if err != nil {
		return nil
	}
	defer f.Close()
	return residentRanges(f, dataRanges(f))
}

func fileRanges(path string) []pageRange {
	f, err := openJail(path, os.O_RDONLY)
	if err != nil {
		return nil
	}
	defer f.Close()
	return dataRanges(f)
}

// saveWS replaces dir's working set. No fsync: it is a hint.
func saveWS(dir string, ranges []pageRange) {
	path := filepath.Join(dir, wsFile)
	ranges = mergeRanges(ranges, wsMergeGap, wsMaxBytes)
	if len(ranges) == 0 {
		os.Remove(path)
		return
	}
	if err := writeJSONNoSync(path, ranges, 0o600); err != nil {
		log.Printf("%s: %v", path, err)
	}
}

func loadWS(dir string) []pageRange {
	f, err := os.OpenFile(filepath.Join(dir, wsFile), os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []pageRange
	if json.NewDecoder(io.LimitReader(f, wsMaxFile)).Decode(&out) != nil {
		return nil
	}
	return mergeRanges(out, wsMergeGap, wsMaxBytes)
}

// copyWS carries a working set along with a copy of its memory file.
func copyWS(src, dst string) { saveWS(dst, loadWS(src)) }

// prefetchMem starts reading v's working set into the page cache and returns: the
// restore meanwhile sets up the network and starts the VMM.
func (m *Manager) prefetchMem(v VM) {
	ranges := loadWS(m.vmDir(v.ID))
	if len(ranges) == 0 {
		return
	}
	f, err := openJail(filepath.Join(m.root(v.ID), memFile), os.O_RDONLY)
	if err != nil {
		return
	}
	prefetch := m.prefetchFn
	if prefetch == nil {
		prefetch = readAhead
	}
	go func() {
		defer f.Close()
		prefetch(f, ranges)
	}()
}
