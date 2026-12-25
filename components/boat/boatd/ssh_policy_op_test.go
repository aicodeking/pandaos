package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// The policy goes through the agent op when the agent has it, and through today's exec
// when it does not (an old image) or when the guest's helper file is another one.
func TestSSHPolicyOpAndFallback(t *testing.T) {
	proof := func(r sshPolicyRequest) map[string]any {
		_, digest, _ := canonicalSSHConfig(r.Config)
		return map[string]any{"version": 1, "config_digest": digest, "boot_epoch": r.BootEpoch, "readiness": true}
	}
	const both = "install-and-verify,rotate-token"
	for _, c := range []struct {
		name  string
		reply func(sshPolicyRequest) map[string]any
		execs int
		asked string // the op, for an install and a rotation
		fails bool
	}{
		{"op", func(r sshPolicyRequest) map[string]any { return map[string]any{"ok": true, "proof": proof(r)} }, 0, both, false},
		{"old agent", func(sshPolicyRequest) map[string]any {
			return map[string]any{"error": "unknown op: 'ssh_policy'", "code": "invalid_argument"}
		}, 1, "install-and-verify", false},
		{"other helper", func(sshPolicyRequest) map[string]any {
			return map[string]any{"error": "helper digest mismatch", "code": "helper_mismatch"}
		}, 1, both, false},
		{"foreign proof", func(r sshPolicyRequest) map[string]any {
			p := proof(r)
			p["boot_epoch"] = "another boot"
			return map[string]any{"ok": true, "proof": p}
		}, -1, "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			m, _ := newTestManager(t, nil)
			v, err := m.Create(context.Background(), CreateReq{Team: "blue"})
			if err != nil {
				t.Fatal(err)
			}
			sock := filepath.Join(m.root(v.ID), vsockUDS)
			if err := os.Rename(sock, sock+".old"); err != nil {
				t.Fatal(err)
			}
			req := sshPolicyRequest{Version: 1, BootEpoch: v.SSHBootEpoch, HelperB64: b64("#!/usr/bin/env python3\n# rotate-token install-and-verify\n"),
				Config: sshPolicyConfig{Version: 1, URL: "https://api.example/v1/vms/" + v.ID + "/ssh/authorize", Token: "secret-token",
					VMID: v.ID, TeamID: v.Team, BootEpoch: v.SSHBootEpoch, Users: []string{"dev"}}}
			var mu sync.Mutex
			var modes []string
			execs := 0
			agentPeer(t, m, v, func(q map[string]any) []map[string]any {
				mu.Lock()
				defer mu.Unlock()
				switch q["op"] {
				case "ssh_policy":
					modes = append(modes, q["mode"].(string))
					return []map[string]any{c.reply(req)}
				case "exec":
					execs++
					if c.fails {
						return []map[string]any{{"exit": 1}}
					}
					return sshAttest(req)
				}
				return []map[string]any{{"ok": true}}
			})
			_, err = m.installSSHPolicy(context.Background(), v.ID, req)
			if c.fails {
				if now, _ := m.get(v.ID); err == nil || now.SSHPolicyReady {
					t.Fatalf("a proof of another boot was accepted: %v %+v", err, now)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			req.Config.Token, req.Config.Generation = "next-token", 1
			if _, err := m.installSSHPolicy(context.Background(), v.ID, req); err != nil {
				t.Fatal(err)
			}
			mu.Lock()
			defer mu.Unlock()
			if got := strings.Join(modes, ","); got != c.asked || execs != 2*c.execs {
				t.Fatalf("ops %q, execs %d, want %d", got, execs, 2*c.execs)
			}
		})
	}
}
