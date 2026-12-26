//go:build !linux

package main

import "os"

func residentRanges(*os.File, []pageRange) []pageRange { return nil }
func readAhead(*os.File, []pageRange)                  {}
