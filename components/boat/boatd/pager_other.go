//go:build !linux

package main

import "errors"

func (realProcs) StartPager(VM, string, []pageRange, []*memLayer, int, int, int, int) (int, error) {
	return 0, errors.New("userfaultfd is Linux-only")
}

func runPager([]string) error { return errors.New("userfaultfd is Linux-only") }
