package main

import (
	"context"
	"log"
	"path/filepath"
)

// rehearseReads puts what a create runs next in the guest into its page cache: the
// programs of set_identity, of the SSH policy install and of a first exec.
const rehearseReads = `for b in ip hostname ssh-keygen systemctl python3 bash sh true sshd useradd; do
  p=$(command -v "$b") && { cat "$p"; ldd "$p" 2>/dev/null | grep -o '/[^ ]*' | xargs -r cat; }
done >/dev/null 2>&1
cat /usr/local/libexec/boat-ssh-authorize /usr/lib/openssh/sshd-* >/dev/null 2>&1
python3 -c 'import argparse, base64, hashlib, json, pathlib, pwd, grp, re, stat, subprocess, tempfile, urllib.request' 2>/dev/null
/usr/sbin/sshd -T >/dev/null 2>&1
systemctl show ssh.service >/dev/null 2>&1
true`

// rehearse runs a create's own guest steps once on a template VM whose page cache was
// just dropped. Without it every restored copy reads ip, ssh-keygen and their libraries
// from its own cold disk clone. The identity this leaves in the template is a throwaway:
// a create reseeds the CRNG and sets its own before the VM is handed out, and the agent
// refuses set_identity without a new reseed. Best effort: a template without it only
// restores slower.
func (m *Manager) rehearse(ctx context.Context, v VM, sock string) {
	m.reseed(ctx, v, sock)
	if _, err := agentCall(ctx, sock, m.identityReq(v)); err != nil {
		log.Printf("warm: rehearse identity: %v", err)
	}
	if err := agentRun(ctx, sock, []string{"sh", "-c", rehearseReads}, 30); err != nil {
		log.Printf("warm: rehearse: %v", err)
	}
	if _, err := agentCall(ctx, sock, map[string]any{"op": "sync"}); err != nil { // keys written above, cache kept
		log.Printf("warm: rehearse sync: %v", err)
	}
}

// policyRehearsal is what the SSH policy install runs.
const policyRehearsal = `
systemctl stop ssh.service
systemctl start ssh.service
systemctl show ssh.service ssh.socket >/dev/null
python3 -I /usr/local/libexec/boat-ssh-authorize rehearse
true`

// spareRehearsal also stops and starts sshd as the policy install will. It ends stopped
// where the API installs the policy (that starts it, with the VM's own host keys), and
// running where nothing else would start it.
const spareRehearsal = rehearseReads + policyRehearsal

const spareExecs = 30

// rehearseSpare maps the pages of a create's next guest steps. Best effort.
func (m *Manager) rehearseSpare(ctx context.Context, v VM) {
	script := spareRehearsal
	if !m.cfg.standaloneReady(v) {
		script += "\nsystemctl stop ssh.service"
	}
	if err := agentRun(ctx, filepath.Join(m.root(v.ID), vsockUDS), []string{"sh", "-c", script}, 30); err != nil {
		log.Printf("%s: rehearse: %v", v.ID, err)
	}
	// Each exec takes free guest pages that nothing touched yet, some 100 faults, until they
	// come round again.
	for range spareExecs {
		if agentRun(ctx, filepath.Join(m.root(v.ID), vsockUDS), []string{"true"}, 5) != nil {
			return
		}
	}
}

// agentRun execs argv as root in the guest and waits for its end, ignoring its output.
func agentRun(ctx context.Context, sock string, argv []string, timeoutS int) error {
	a, err := dialAgent(ctx, sock)
	if err != nil {
		return err
	}
	defer a.Close()
	if err := a.send(map[string]any{"op": "exec", "argv": argv, "user": "root", "timeout_s": timeoutS}); err != nil {
		return err
	}
	for {
		if _, r, err := a.recv(); err != nil || r.final() {
			return err
		}
	}
}

// recordWarmWS restores a fresh template once, for nobody, and saves which of its memory
// pages the restore, the identity change and a first exec touched (see memws.go).
func (m *Manager) recordWarmWS(ctx context.Context, image, size string) error {
	dir := m.warmDir(image, size)
	v, err := m.createFrom(ctx, CreateReq{Team: warmTeam, Image: image, Size: size}, dir)
	if err != nil {
		return err
	}
	defer m.Delete(context.WithoutCancel(ctx), v.ID)
	if err := agentRun(ctx, filepath.Join(m.root(v.ID), vsockUDS), []string{"python3", "-c", "import json, subprocess"}, 10); err != nil {
		return err
	}
	need := touchedRanges(filepath.Join(m.root(v.ID), memFile))
	if m.pagerOf(v.ID) != 0 {
		if err := agentRun(ctx, filepath.Join(m.root(v.ID), vsockUDS), []string{"sh", "-c", policyRehearsal}, 30); err != nil {
			return err
		}
		need = m.pagerFaults(v.ID, wsPage)
	}
	saveWS(dir, need, nil)
	var n int64
	for _, r := range loadWS(dir) {
		n += r[1]
	}
	log.Printf("warm %s@%s: working set %d MiB", image, size, n>>20)
	return nil
}
