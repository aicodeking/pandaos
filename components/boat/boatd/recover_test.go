package main

import "testing"

// boatd restarted while a dump kept Firecracker from answering for longer than one try:
// the adopted VM must not stay paused while it is listed as running.
func TestUnpauseTriesUntilTheVMRuns(t *testing.T) {
	oldRetries, oldWait := resumeRetries, unpauseWait
	resumeRetries, unpauseWait = nil, 0 // every refusal ends a try
	t.Cleanup(func() { resumeRetries, unpauseWait = oldRetries, oldWait })
	m, h := newTestManager(t, nil)
	v := mustCreate(t, m, CreateReq{Team: "t"})
	m.closeWatches()
	f := h.fc(v.PID)
	f.mu.Lock()
	f.paused = true // left paused for a dump by the boatd that died
	f.mu.Unlock()
	h.mu.Lock()
	h.failResume = 3
	h.mu.Unlock()
	m2, err := newManager(m.cfg, h.run, h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m2.closeWatches)
	eventually(t, "the adopted VM to run", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return !f.paused })
	if x, _ := m2.get(v.ID); x.State != Running || x.PID != v.PID {
		t.Fatalf("%+v", x)
	}
	h.mu.Lock()
	left := h.failResume
	h.mu.Unlock()
	if left != 0 {
		t.Fatalf("%d refusals left", left)
	}
}
