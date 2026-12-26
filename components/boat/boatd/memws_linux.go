package main

import (
	"os"
	"syscall"
	"unsafe"
)

const (
	fadvWillNeed = 3
	readAheadMax = 2 << 20 // bytes per call, so that the first ranges are not queued behind the last
)

// residentRanges: which pages of ranges are in f's page cache (mincore(2)).
func residentRanges(f *os.File, ranges []pageRange) []pageRange {
	page := int64(os.Getpagesize())
	var out []pageRange
	for _, r := range ranges {
		start := r[0] / page * page
		b, err := syscall.Mmap(int(f.Fd()), start, int(r[0]+r[1]-start), syscall.PROT_READ, syscall.MAP_SHARED)
		if err != nil {
			continue
		}
		vec := make([]byte, (int64(len(b))+page-1)/page)
		_, _, e := syscall.Syscall(syscall.SYS_MINCORE, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(&vec[0])))
		syscall.Munmap(b)
		if e != 0 {
			continue
		}
		out = append(out, setPages(vec, start, page)...)
	}
	return out
}

func readAhead(f *os.File, ranges []pageRange) {
	for _, r := range ranges {
		for off, end := r[0], r[0]+r[1]; off < end; off += readAheadMax {
			syscall.Syscall6(syscall.SYS_FADVISE64, f.Fd(), uintptr(off), uintptr(min(readAheadMax, end-off)), fadvWillNeed, 0, 0)
		}
	}
}

// setPages turns a mincore vector into ranges.
func setPages(vec []byte, start, page int64) (out []pageRange) {
	for i := 0; i < len(vec); i++ {
		if vec[i]&1 == 0 {
			continue
		}
		j := i
		for j < len(vec) && vec[j]&1 != 0 {
			j++
		}
		out = append(out, pageRange{start + int64(i)*page, int64(j-i) * page})
		i = j
	}
	return out
}
