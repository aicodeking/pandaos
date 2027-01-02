package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestRefusedStopNamesTheForcedOne(t *testing.T) {
	for _, errCode := range []string{"memory_not_saved", "memory_not_saved_paused"} {
		t.Run(errCode, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == "POST" {
					w.WriteHeader(507)
					io.WriteString(w, `{"error":{"code":"`+errCode+`","message":"The VM was not stopped.","request_id":"req_1"}}`)
					return
				}
				io.WriteString(w, `{"vms":[{"id":"vm1","name":"dev","state":"running"}]}`)
			}))
			defer srv.Close()
			home := t.TempDir()
			for _, asJSON := range []bool{false, true} {
				var out, errw bytes.Buffer
				a := &app{out: &out, errw: &errw, in: strings.NewReader(""), getenv: func(k string) string {
					return map[string]string{"HOME": home, "BOAT_CONFIG": filepath.Join(home, "c"), "BOAT_URL": srv.URL, "BOAT_API_KEY": "k"}[k]
				}}
				args := []string{"stop", "dev"}
				if asJSON {
					args = append(args, "--json")
				}
				if code := a.run(args); code != 1 || !strings.Contains(errw.String(), "The VM was not stopped.") {
					t.Fatalf("exit %d: %s", code, errw.String())
				}
				if !asJSON && !strings.Contains(errw.String(), "boat stop dev --force") {
					t.Errorf("no way out named: %s", errw.String())
				}
				if asJSON && !strings.Contains(errw.String(), `"code":"`+errCode+`"`) {
					t.Errorf("%s", errw.String())
				}
			}
		})
	}
}
