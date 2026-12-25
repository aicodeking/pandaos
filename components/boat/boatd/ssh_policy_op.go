package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// sshPolicyOp runs the policy helper inside the guest agent (op ssh_policy), which saves
// starting python3 and importing the helper for it. The agent runs exactly the helper
// bytes with helperDigest and answers with the same proof the helper prints.
//
// handled is false when the exec path has to do it: an agent without the op, one that
// answers without a proof, or another helper on the guest's disk. An agent without the op
// is asked once per team and image: a guest can only make its own team's path longer.
func (m *Manager) sshPolicyOp(ctx context.Context, v VM, sock, mode, helperDigest string, config []byte, digest, epoch string, check func() error) (handled bool, err error) {
	image := [2]string{v.Team, v.Image}
	if _, old := m.noPolicyOp.Load(image); old {
		return false, nil
	}
	if err := check(); err != nil {
		return true, err
	}
	raw, _, err := agentRaw(ctx, sock, map[string]any{"op": "ssh_policy", "mode": mode,
		"helper_sha256": helperDigest, "config_b64": base64.StdEncoding.EncodeToString(config)})
	var ae *agentErr
	if errors.As(err, &ae) && strings.HasPrefix(ae.msg, "unknown op") {
		m.noPolicyOp.Store(image, true)
		return false, nil
	}
	if errors.As(err, &ae) && ae.code == "helper_mismatch" {
		return false, nil
	}
	if err != nil {
		return true, fmt.Errorf("SSH policy %s: %w", mode, err)
	}
	var rep struct {
		Proof json.RawMessage `json:"proof"`
	}
	if err := json.Unmarshal(raw, &rep); err != nil {
		return true, fmt.Errorf("SSH policy reply: %w", err)
	}
	if len(rep.Proof) == 0 {
		return false, nil
	}
	if err := check(); err != nil {
		return true, err
	}
	var proof sshPolicyGuestProof
	dec := json.NewDecoder(bytes.NewReader(rep.Proof))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&proof); err != nil {
		return true, fmt.Errorf("SSH policy proof: %w", err)
	}
	return true, proof.matches(digest, epoch)
}

func (p sshPolicyGuestProof) matches(digest, epoch string) error {
	if p.Version != 1 || p.ConfigDigest != digest || p.BootEpoch != epoch || !p.Readiness {
		return errors.New("SSH policy proof mismatch")
	}
	return nil
}
