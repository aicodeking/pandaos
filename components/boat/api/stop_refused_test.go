package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"
)

// boatd refuses a stop whose memory it cannot save: the user is told that the VM runs on, why
// and what to do, and never where on the host.
func TestRefusedStopSaysWhatToDo(t *testing.T) {
	for kind, want := range map[string]string{
		"memory_not_saved":        "The VM was not stopped because its memory could not be saved. If the disk is full, free space, then stop it again. To end it without its memory, stop it with force; running programs and unsaved writes are lost.",
		"memory_not_saved_paused": "The VM could not be stopped and is paused because its memory could not be saved. If the disk is full, free space (check journalctl -u boatd for the cause), then stop it again. To end it without its memory, run `boat stop <vm> --force` (or stop it with force); running programs and unsaved writes are lost.",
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
			if b, _ := json.Marshal(out); strings.Contains(string(b), "/var/lib/boat") || !strings.Contains(string(b), "failing") || !strings.Contains(string(b), kind) {
				t.Errorf("%s: the operation of the %s stop: %s", kind, after, b)
			}
		}
		st, out := e.do(e.owner, "POST", "/v1/vms/"+id+"/stop", nil)
		got, _ := out["error"].(map[string]any)
		if st != 507 || got["code"] != kind || got["message"] != want {
			t.Errorf("%s: /v1 stop: %d %v", kind, st, out)
		}
		operation("/v1")
		st, out, _ = e.compat(e.owner, "POST", "/api/v1/sandboxes/"+id+"/stop", nil, nil)
		if st != 507 || out["code"] != kind || out["message"] != want {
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

// Non-507 boatd errors (500 with host paths, or transport/URL errors) must never leak raw
// boatd error strings into the HTTP response or the persisted stop operation.
func TestStopNon507ErrorDoesNotLeakInternals(t *testing.T) {
	t.Run("upstream_500_host_path", func(t *testing.T) {
		e := setup(t)
		_, out, _ := e.compat(e.owner, "POST", "/api/v1/sandboxes", nil, nil)
		id := out["sandbox"].(map[string]any)["id"].(string)
		e.boatd.mu.Lock()
		e.boatd.failStop = true
		e.boatd.failStopMsg = "rename /var/lib/boat/vms/secret/vm.json: input/output error"
		e.boatd.mu.Unlock()

		st, out := e.do(e.owner, "POST", "/v1/vms/"+id+"/stop", nil)
		got, _ := out["error"].(map[string]any)
		if st != 502 || got["code"] != "upstream_error" || got["message"] != "vm manager error" {
			t.Fatalf("unexpected /v1 stop error: %d %v", st, out)
		}
		_, sb, _ := e.compat(e.owner, "GET", "/api/v1/sandboxes/"+id, nil, nil)
		b, _ := json.Marshal(sb)
		for _, leak := range []string{"/var/lib/boat", "secret", "input/output error", "boatd: HTTP"} {
			if strings.Contains(string(b), leak) {
				t.Fatalf("persisted stop op leaked %q: %s", leak, b)
			}
		}
		if !strings.Contains(string(b), "upstream_error") || !strings.Contains(string(b), "vm manager error") {
			t.Fatalf("persisted stop op missing sanitized error: %s", b)
		}
	})

	t.Run("transport_error_url", func(t *testing.T) {
		e := setup(t)
		_, out, _ := e.compat(e.owner, "POST", "/api/v1/sandboxes", nil, nil)
		id := out["sandbox"].(map[string]any)["id"].(string)

		target, err := url.Parse(e.srv.boatd.base)
		if err != nil {
			t.Fatal(err)
		}
		rp := httputil.NewSingleHostReverseProxy(target)
		px := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/stop") {
				if hj, ok := w.(http.Hijacker); ok {
					conn, _, err := hj.Hijack()
					if err == nil {
						conn.Close()
						return
					}
				}
			}
			rp.ServeHTTP(w, r)
		}))
		defer px.Close()
		e.srv.boatd = newBoatd(px.URL)

		st, out := e.do(e.owner, "POST", "/v1/vms/"+id+"/stop", nil)
		got, _ := out["error"].(map[string]any)
		if st != 502 || got["code"] != "upstream_unavailable" || got["message"] != "vm manager unavailable" {
			t.Fatalf("unexpected /v1 stop error: %d %v", st, out)
		}
		_, sb, _ := e.compat(e.owner, "GET", "/api/v1/sandboxes/"+id, nil, nil)
		b, _ := json.Marshal(sb)
		for _, leak := range []string{"http://", "127.0.0.1", "EOF", "/vms/"} {
			if strings.Contains(string(b), leak) {
				t.Fatalf("persisted stop op leaked %q: %s", leak, b)
			}
		}
		if !strings.Contains(string(b), "upstream_unavailable") || !strings.Contains(string(b), "vm manager unavailable") {
			t.Fatalf("persisted stop op missing sanitized error: %s", b)
		}
	})
}
