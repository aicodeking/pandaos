package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func init() { // StartPager runs its own executable, which is the test's
	if len(os.Args) > 2 && os.Args[1] == pagerArg {
		if err := runPager(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}
}

// The real pager process has no more than a jailed VMM: needs root, as boatd does.
func TestPagerIsLockedUp(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root")
	}
	const uid, gid, parent = 654321, 654322, "boat-pager-test"
	base := t.TempDir()
	root := filepath.Join(base, "vms", "vm-a", "firecracker", "vm-a", "root")
	cg := filepath.Join(cgroupRoot, parent)
	if err := os.MkdirAll(filepath.Join(cg, "vm-a"), 0o755); err != nil {
		t.Skipf("no cgroups: %v", err)
	}
	t.Cleanup(func() { os.Remove(filepath.Join(cg, "vm-a")); os.Remove(cg) })
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, memFile), make([]byte, 1<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	vmm := exec.Command("sleep", "600")
	if err := vmm.Start(); err != nil {
		t.Fatal(err)
	}
	defer vmm.Process.Kill()
	cfg := defaultConfig()
	cfg.RunDir, cfg.CgroupParent, cfg.cgroupLimits, cfg.Jailer = filepath.Join(base, "run"), parent, true, "/usr/bin/jailer"
	p := realProcs{cfg}
	pid, err := p.StartPager(VM{ID: "vm-a"}, root, nil, nil, pagerCluster, uid, gid, vmm.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	proc := func(name string) string { return fmt.Sprintf("/proc/%d/%s", pid, name) }
	owner := func(name string) int {
		st, err := os.Stat(proc(name))
		if err != nil {
			t.Fatalf("the pager ended: %v; log: %s", err, tailOf(filepath.Join(base, "vms", "vm-a", "firecracker.log"), 500))
		}
		return int(st.Sys().(*syscall.Stat_t).Uid)
	}
	ids := func(n int) string { return strings.TrimSuffix(strings.Repeat(strconv.Itoa(n)+" ", 4), " ") }
	status := func(path string) map[string]string {
		b, _ := os.ReadFile(path)
		out := map[string]string{}
		for _, l := range strings.Split(string(b), "\n") {
			k, v, _ := strings.Cut(l, ":")
			out[k] = strings.Join(strings.Fields(v), " ")
		}
		return out
	}
	eventually(t, "the pager to lock itself up", func() bool {
		return owner("environ") == 0 && status(proc("status"))["Uid"] == ids(uid)
	})
	tasks, _ := filepath.Glob(proc("task/*/status"))
	for _, task := range tasks {
		s := status(task)
		if len(s) < 5 {
			continue // the thread ended
		}
		for k, want := range map[string]string{"Uid": ids(uid), "Gid": ids(gid), "Groups": "", "NoNewPrivs": "1",
			"CapInh": "0000000000000000", "CapPrm": "0000000000000000", "CapEff": "0000000000000000", "CapAmb": "0000000000000000"} {
			if s[k] != want {
				t.Errorf("%s: %s is %q, want %q", task, k, s[k], want)
			}
		}
	}
	if len(tasks) < 2 {
		t.Errorf("%d threads seen", len(tasks))
	}
	if got, _ := os.Readlink(proc("root")); got != filepath.Join(cfg.RunDir, pagerJail) {
		t.Errorf("its root is %q", got)
	}
	if in, err := os.ReadDir(filepath.Join(cfg.RunDir, pagerJail)); err != nil || len(in) != 0 {
		t.Errorf("its root holds %v: %v", in, err)
	}
	for _, ns := range []string{"net", "pid", "ipc"} {
		mine, _ := os.Readlink("/proc/self/ns/" + ns)
		if its, err := os.Readlink(proc("ns/" + ns)); err != nil || its == mine {
			t.Errorf("it shares boatd's %s namespace: %v", ns, err)
		}
	}
	if b, _ := os.ReadFile(proc("cgroup")); !strings.Contains(string(b), parent+"/vm-a") {
		t.Errorf("its cgroup is %q", b)
	}
	fds, _ := os.ReadDir(proc("fd"))
	for _, fd := range fds { // an open dir would lead out of the root
		if st, err := os.Stat(proc("fd/" + fd.Name())); err == nil && st.IsDir() {
			t.Errorf("fd %s is a dir", fd.Name())
		}
	}
	for range 20 { // boatd's next children: none comes from the thread that started the pager
		if b, err := exec.Command("grep", "NoNewPrivs", "/proc/self/status").Output(); err != nil || strings.Fields(string(b))[1] != "0" {
			t.Fatalf("a later child of boatd: %q, %v", b, err)
		}
	}
	vmm.Process.Kill()
	vmm.Wait()
	eventually(t, "the pager to end with its VMM", func() bool { return !p.Alive(pid, "vm-a") })
}
