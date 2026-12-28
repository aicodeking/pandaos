package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// boatd refuses a stop whose memory it cannot save: the user is told that the VM runs on, why
// and what to do, and never where on the host.
func TestRefusedStopSaysWhatToDo(t *testing.T) {
	for kind, want := range map[string]string{
		"memory_not_saved":        "The VM was not stopped because its memory could not be saved. If the disk is full, free space, then stop it again. To end it without its memory, stop it with force; running programs and unsaved writes are lost.",
		"memory_not_saved_paused": "The VM could not be stopped and is paused. Stop it again, or stop it with force to end it without its memory.",
	} {
		e := setup(t)
		_, out, _ := e.compat(e.owner, "POST", "/api/v1/sandboxes", nil, nil)
		id := out["sandbox"].(map[string]any)["id"].(string)
		e.boatd.mu.Lock()
		e.boatd.refuseStop = kind
		e.boatd.mu.Unlock()

		operation := func(after string) {
			t.Helper()
			_, out, _ := e.compat(e.owner, "GET", "/api/v1/sandboxes/"+id, nil, nil)
			if b, _ := json.Marshal(out); strings.Contains(string(b), "/var/lib/boat") || !strings.Contains(string(b), "failing") {
				t.Errorf("%s: the operation of the %s stop: %s", kind, after, b)
			}
		}
		st, out := e.do(e.owner, "POST", "/v1/vms/"+id+"/stop", nil)
		got, _ := out["error"].(map[string]any)
		if st != 507 || got["code"] != "memory_not_saved" || got["message"] != want {
			t.Errorf("%s: /v1 stop: %d %v", kind, st, out)
		}
		operation("/v1")
		st, out, _ = e.compat(e.owner, "POST", "/api/v1/sandboxes/"+id+"/stop", nil, nil)
		if st != 507 || out["code"] != "memory_not_saved" || out["message"] != want {
			t.Errorf("%s: sandbox stop: %d %v", kind, st, out)
		}
		// A type change stops the VM first, and is refused with it.
		st, out, _ = e.compat(e.owner, "PATCH", "/api/v1/sandboxes/"+id, map[string]any{"type": "large"}, nil)
		if b, _ := json.Marshal(out); st < 400 || strings.Contains(string(b), "vm manager error") {
			t.Errorf("%s: type change: %d %s", kind, st, b)
		}
		operation("sandbox")
		if st, out := e.do(e.owner, "POST", "/v1/vms/"+id+"/stop", map[string]any{"force": true}); st != 200 {
			t.Errorf("%s: forced stop: %d %v", kind, st, out)
		}
	}
}
