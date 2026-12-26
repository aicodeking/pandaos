package main

import "testing"

func TestPublicVMHidesInternalFields(t *testing.T) {
	out := publicVM(VM{"id": "vm-1", "error": "x", "env": map[string]any{"K": "v"}, "need_identity": true})
	if len(out) != 2 || out["id"] != "vm-1" || out["error"] != "x" {
		t.Fatalf("%v", out)
	}
}
