package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func spareManager(t *testing.T, mod func(*Config)) (*Manager, *fakeHost, VM) {
	t.Helper()
	m, h := newTestManager(t, mod)
	warmed(t, m)
	return m, h, addSpare(t, m, "t")
}

func addSpare(t *testing.T, m *Manager, team string) VM {
	t.Helper()
	k := testSpare(m)
	k.team = team
	if err := m.buildSpare(context.Background(), k); err != nil {
		t.Fatal(err)
	}
	for _, v := range m.list(team) {
		if v.Spare {
			return v
		}
	}
	t.Fatal("no spare")
	return VM{}
}

func mustCreate(t *testing.T, m *Manager, r CreateReq) VM {
	t.Helper()
	v, err := m.Create(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestSpareIsTakenOnceAndOnlyByItsTeam(t *testing.T) {
	m, h, s := spareManager(t, nil)
	if v := mustCreate(t, m, CreateReq{Team: "other"}); v.ID == s.ID {
		t.Fatal("another team got the spare")
	}
	h.mu.Lock()
	starts := h.starts
	h.mu.Unlock()
	f := h.fcOf(t, m, s.ID)
	before := len(f.idents)
	a := mustCreate(t, m, CreateReq{Team: "t", Name: "mine", TTLS: 60, Labels: map[string]string{"a": "b"}, Env: map[string]string{"K": "v"}})
	if a.ID != s.ID || h.starts != starts {
		t.Fatalf("got %s with %d new VMMs, want the spare %s", a.ID, h.starts-starts, s.ID)
	}
	if a.State != Running || !a.AgentReady || a.Spare || a.PendingCopy || a.Name != "mine" || a.ExpiresAt == nil || a.Labels["a"] != "b" || a.StartedAt == nil {
		t.Fatalf("taken spare: %+v", a)
	}
	f.mu.Lock()
	if len(f.idents) != before+1 || f.idents[before]["hostname"] != "mine" || f.env["K"] != "v" {
		t.Fatalf("identity of a taken spare: %v env %v", f.idents, f.env)
	}
	f.mu.Unlock()
	if b := mustCreate(t, m, CreateReq{Team: "t"}); b.ID == s.ID {
		t.Fatal("a spare was handed out twice")
	}
}

func TestSpareIsInvisibleQuarantinedAndNotBilled(t *testing.T) {
	m, _, s := spareManager(t, nil)
	srv := m.routes()
	for _, path := range []string{"/v1/vms", "/v1/vms?include_pending=true", "/v1/vms?view=ssh&include_pending=true",
		"/v1/vms/ssh-summary?include_pending=true", "/v1/vms/" + s.ID + "?include_pending=true", "/v1/vms/" + s.ID + "?view=ssh&include_pending=true", "/v1/usage"} {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if strings.Contains(rec.Body.String(), s.ID) || strings.Contains(rec.Body.String(), `"team":"t"`) {
			t.Errorf("%s shows the spare: %s", path, rec.Body.String())
		}
	}
	if v, _ := m.get(s.ID); v.State == Running || v.StartedAt != nil || v.sshNetworkReady() || m.publishedQuarantined[s.ID] == "" {
		t.Fatalf("spare is billed or open: %+v", v)
	}
	if _, err := m.sock(s.ID); err == nil {
		t.Fatal("a spare takes execs")
	}
}

// A spare counts against the host's memory, and gives way to anything real.
func TestSpareCountsInAdmissionAndYields(t *testing.T) {
	var one int
	m, _, s := spareManager(t, func(c *Config) {
		one = c.Sizes["default"].MemMiB + c.VMOverheadMiB
		c.HostReserveMiB, c.MemOvercommit, c.HostMemMiB = 0, 1, 2*one
	})
	m.mu.Lock()
	size := m.cfg.Sizes["default"]
	free := m.quotaLocked("other", size, "") == nil
	m.mu.Unlock()
	if !free {
		t.Fatal("one spare of two slots, yet nothing fits")
	}
	mustCreate(t, m, CreateReq{Team: "other"})
	m.mu.Lock()
	full := m.quotaLocked("other", size, "") != nil
	m.mu.Unlock()
	if !full {
		t.Fatal("the spare's memory is not counted")
	}
	if err := m.buildSpare(context.Background(), spareKey{"third", m.cfg.DefaultImage, "default"}); err == nil {
		t.Fatal("a spare was built on a full host")
	}
	mustCreate(t, m, CreateReq{Team: "other"})
	if _, err := m.get(s.ID); err == nil {
		t.Fatal("the spare did not give way to a real VM")
	}
	if _, err := m.Create(context.Background(), CreateReq{Team: "t"}); err == nil {
		t.Fatal("a full host admitted a VM")
	}
}

func TestSpareCountsInTeamQuota(t *testing.T) {
	m, _, s := spareManager(t, func(c *Config) { c.Teams = map[string]TeamPolicy{"t": {MaxVMs: 1}} })
	v := mustCreate(t, m, CreateReq{Team: "t"})
	if v.ID != s.ID {
		t.Fatal("the team's only slot did not go to its spare")
	}
	if _, err := m.Create(context.Background(), CreateReq{Team: "t"}); err == nil {
		t.Fatal("maxVMs 1 admitted two")
	}
}

func TestDeadOrStaleSpareFallsBack(t *testing.T) {
	m, h, s := spareManager(t, nil)
	h.Kill(s.PID)
	if v := mustCreate(t, m, CreateReq{Team: "t"}); v.ID == s.ID || !v.AgentReady {
		t.Fatalf("dead spare: %+v", v)
	}
	if _, err := m.get(s.ID); err == nil {
		t.Fatal("the dead spare was kept")
	}
	s = addSpare(t, m, "t")
	m.cfg.BootArgs += " changed" // another template from here on
	m.reapSpares()
	if _, err := m.get(s.ID); err == nil {
		t.Fatal("a spare of a replaced template was kept")
	}
}

func TestSparesGoWithBoatd(t *testing.T) {
	m, h, s := spareManager(t, nil)
	m.cfg.WarmSpares, m.spares.delay = 1, 0
	m.closeSpares()
	m.refillSpare(CreateReq{Team: "t", Image: m.cfg.DefaultImage, Size: m.cfg.DefaultSize})
	m.spares.wg.Wait()
	if _, err := m.get(s.ID); err == nil || h.Alive(s.PID, s.ID) || len(m.list("")) != 0 {
		t.Fatal("a stopped boatd left a spare")
	}
}

func TestCreateRefillsTheSpare(t *testing.T) {
	m, _, s := spareManager(t, nil)
	m.cfg.WarmSpares, m.spares.delay = 1, 0
	mustCreate(t, m, CreateReq{Team: "t"})
	m.spares.wg.Wait()
	n, ok := m.spares.pop(testSpare(m))
	if !ok || n.id == s.ID {
		t.Fatalf("no new spare: %+v %v", n, ok)
	}
}

// A spare is not built beside an operation, unless the host never gets quiet.
func TestSpareWaitsForAQuietHost(t *testing.T) {
	var g opGauge
	g.add(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if g.waitQuiet(ctx, 0, time.Hour) {
		t.Fatal("went on beside an operation")
	}
	if !g.waitQuiet(context.Background(), time.Hour, 0) {
		t.Fatal("waited for ever on a busy host")
	}
	g.add(-1)
	if !g.waitQuiet(context.Background(), 0, time.Hour) {
		t.Fatal("did not go on when the operation ended")
	}
	ctx, cancel = context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if g.waitQuiet(ctx, time.Hour, time.Hour) {
		t.Fatal("an operation just ended")
	}

	m, _, _ := spareManager(t, nil)
	v := mustCreate(t, m, CreateReq{Team: "t"})
	if _, err := m.Stop(context.Background(), v.ID, ""); err != nil {
		t.Fatal(err)
	}
	if m.opsIn.active != 0 || m.opsIn.last.IsZero() {
		t.Fatalf("%d operations left", m.opsIn.active)
	}
}

func TestSparesNeedTheWarmPool(t *testing.T) {
	c := defaultConfig()
	c.WarmSpares = 1
	if err := c.validate(); err == nil {
		t.Fatal("warmSpares without warmPool accepted")
	}
}

func TestSpareRunsAtLowCPUWeightUntilTaken(t *testing.T) {
	old := cgroupRoot
	cgroupRoot = t.TempDir()
	t.Cleanup(func() { cgroupRoot = old })
	m, _, s := spareManager(t, nil)
	m.cfg.cgroupLimits = true
	weight := "cpu.weight=" + spareCPUWeight
	if !slices.Contains(jailerArgs(m.cfg, s, 1, 1, "/x"), weight) {
		t.Fatal("a spare starts with a full CPU share")
	}
	dir := filepath.Join(cgroupRoot, m.cfg.CgroupParent, s.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "cpu.weight")
	if err := os.WriteFile(file, []byte(spareCPUWeight), 0o600); err != nil {
		t.Fatal(err)
	}
	v := mustCreate(t, m, CreateReq{Team: "t"})
	if b, _ := os.ReadFile(file); v.ID != s.ID || string(b) != vmCPUWeight {
		t.Fatalf("got %s with cpu.weight %s, want the spare %s with %s", v.ID, b, s.ID, vmCPUWeight)
	}
	if slices.Contains(jailerArgs(m.cfg, v, 1, 1, "/x"), weight) {
		t.Fatal("a taken spare starts with a spare's CPU share")
	}
	s2 := addSpare(t, m, "t") // its cgroup does not take the weight back: not used
	if v := mustCreate(t, m, CreateReq{Team: "t"}); v.ID == s2.ID {
		t.Fatal("a spare stuck at a low CPU share was handed out")
	}
}
