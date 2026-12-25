package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSetPages(t *testing.T) {
	got := setPages([]byte{1, 1, 0, 1}, 8192, 4096)
	if want := []pageRange{{8192, 8192}, {20480, 4096}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
}

func TestResidentRangesOfAFileJustWritten(t *testing.T) {
	p := filepath.Join(t.TempDir(), memFile)
	if err := os.WriteFile(p, make([]byte, 1<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	got := mergeRanges(touchedRanges(p), 0, 1<<30)
	if want := []pageRange{{0, 1 << 20}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	readAhead(f, got) // must not fail or hang on what is already cached
}
