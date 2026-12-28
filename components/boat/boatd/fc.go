package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// Paths inside a VM's root dir. Firecracker runs with cwd = root (plain mode)
// or chrooted into root (jailer), and every path we hand it is relative, so a
// snapshot's vmstate never names a host path: a copy of root/ restores anywhere.
const (
	apiSock  = "fc.sock"
	vsockUDS = "v.sock"
	diskFile = "rootfs.ext4"
	kernFile = "vmlinux"
	memFile  = "mem"
	vmstate  = "vmstate"
)

// fcCallMax bounds a call to a Firecracker that hangs.
const fcCallMax = 10 * time.Minute

// fcClient talks to one Firecracker API socket.
type fcClient struct{ hc *http.Client }

// One connection per call, closed after it: Firecracker's API server refuses
// requests past 10 open connections (503 "Too many open connections"), and an
// idle keep-alive connection of a client nobody reuses stays open for good.
// With one leaked per call, the 5th fork of a running VM failed to resume it
// (boatbench 42818758694) and left it paused.
func newFC(sock string) *fcClient {
	tr := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return dialJail(ctx, sock)
	}}
	return &fcClient{hc: &http.Client{Transport: tr, Timeout: fcCallMax}} // mem dumps of big VMs take a while
}

func (c *fcClient) call(ctx context.Context, method, path string, body any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://fc"+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return fmt.Errorf("firecracker %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return &fcRefused{fmt.Sprintf("firecracker %s %s: HTTP %d: %s", method, path, resp.StatusCode, bytes.TrimSpace(msg))}
	}
	return nil
}

// fcRefused: Firecracker answered a request with an error, as opposed to not at all.
type fcRefused struct{ msg string }

func (e *fcRefused) Error() string { return e.msg }

// pause is quick unless the VMM is hanging on purpose, with the VM's lock held here.
func (c *fcClient) pause(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.call(ctx, "PATCH", "/vm", map[string]string{"state": "Paused"})
}

func (c *fcClient) resume(ctx context.Context) error {
	return c.call(ctx, "PATCH", "/vm", map[string]string{"state": "Resumed"})
}

// snapshot writes a "Full" or "Diff" (pages dirtied since the last snapshot,
// restore or boot; a sparse file) snapshot of a paused VM.
// fsync false leaves the data to writeback: the guest is paused for this call.
func (c *fcClient) snapshot(ctx context.Context, typ, statePath, memPath string, fsync bool) error {
	return c.call(ctx, "PUT", "/snapshot/create", map[string]any{
		"snapshot_type": typ, "snapshot_path": statePath, "mem_file_path": memPath, "sync_snapshot_files": fsync,
	})
}

// restore loads root/{vmstate,mem} (mem is mmapped MAP_PRIVATE, so it stays
// the VM's backing file and the base for its next diff snapshot), points eth0
// at tap0 of the VM's own netns and resumes. VMGenID (Firecracker >= 1.10,
// x86_64) is bumped on every load, so a guest kernel with the vmgenid driver
// reseeds its CRNG on its own as well.
//
// paged: a pager listens on pagerSock and serves mem's pages (pager.go).
func (c *fcClient) restore(ctx context.Context, state string, trackDirty, paged bool) error {
	backend := map[string]string{"backend_type": "File", "backend_path": memFile}
	if paged {
		backend = map[string]string{"backend_type": "Uffd", "backend_path": pagerSock}
	}
	return c.call(ctx, "PUT", "/snapshot/load", map[string]any{
		"snapshot_path":     state,
		"mem_backend":       backend,
		"resume_vm":         true,
		"track_dirty_pages": trackDirty,
		"network_overrides": []map[string]string{{"iface_id": "eth0", "host_dev_name": guestTap}},
	})
}

// tokenBucket is a Firecracker rate limiter refilled every second; nil when unlimited.
func rateLimiter(bytesPerS, opsPerS int64) map[string]any {
	rl := map[string]any{}
	if bytesPerS > 0 {
		rl["bandwidth"] = map[string]int64{"size": bytesPerS, "refill_time": 1000}
	}
	if opsPerS > 0 {
		rl["ops"] = map[string]int64{"size": opsPerS, "refill_time": 1000}
	}
	if len(rl) == 0 {
		return nil
	}
	return rl
}

// putDrive configures the root disk. "auto" asks for io_uring and takes the Sync
// engine when Firecracker refuses it (host kernel < 5.10.51, io_uring disabled).
func (c *fcClient) putDrive(ctx context.Context, v VM, cfg Config) error {
	drive := map[string]any{"drive_id": "rootfs", "path_on_host": diskFile, "is_root_device": true, "is_read_only": false,
		"cache_type": cfg.DiskCache}
	if rl := rateLimiter(int64(cfg.DiskMBps)<<20, int64(cfg.DiskIOPS)); rl != nil {
		drive["rate_limiter"] = rl
	}
	if cfg.DiskEngine == "Sync" {
		drive["io_engine"] = "Sync"
		return c.call(ctx, "PUT", "/drives/rootfs", drive)
	}
	drive["io_engine"] = "Async"
	err := c.call(ctx, "PUT", "/drives/rootfs", drive)
	if err != nil && cfg.DiskEngine == "auto" {
		log.Printf("%s: Async disk engine refused, using Sync: %v", v.ID, err)
		drive["io_engine"] = "Sync"
		return c.call(ctx, "PUT", "/drives/rootfs", drive)
	}
	return err
}

// machineConfig: hugePages backs guest memory with 2 MiB hugetlbfs pages (fewer TLB misses).
func machineConfig(v VM, trackDirty bool, cfg Config) map[string]any {
	mc := map[string]any{"vcpu_count": v.VCPU, "mem_size_mib": v.MemMiB, "smt": false, "track_dirty_pages": trackDirty}
	if cfg.HugePages {
		mc["huge_pages"] = "2M"
	}
	return mc
}

func (c *fcClient) boot(ctx context.Context, v VM, bootArgs string, trackDirty bool, cfg Config) error {
	ctx, cancel := context.WithTimeout(ctx, fcCallMax) // all its calls together
	defer cancel()
	if err := c.putDrive(ctx, v, cfg); err != nil {
		return err
	}
	nic := map[string]any{"iface_id": "eth0", "guest_mac": v.MAC, "host_dev_name": guestTap}
	if rl := rateLimiter(int64(cfg.IngressMbit)*125000, 0); rl != nil {
		nic["rx_rate_limiter"] = rl
	}
	steps := []struct {
		path string
		body any
	}{
		{"/boot-source", map[string]string{"kernel_image_path": kernFile, "boot_args": bootArgs}},
		{"/machine-config", machineConfig(v, trackDirty, cfg)},
		{"/network-interfaces/eth0", nic},
		{"/vsock", map[string]any{"guest_cid": 3, "uds_path": vsockUDS}},
	}
	if cfg.Balloon {
		steps = append(steps, struct {
			path string
			body any
		}{"/balloon", map[string]any{"amount_mib": 0, "deflate_on_oom": true, "free_page_reporting": true}})
	}
	steps = append(steps, struct {
		path string
		body any
	}{"/actions", map[string]string{"action_type": "InstanceStart"}})
	for _, s := range steps {
		if err := c.call(ctx, "PUT", s.path, s.body); err != nil {
			return err
		}
	}
	return nil
}

// procs starts and watches hypervisor processes; tests swap in a fake.
type procs interface {
	// Start launches firecracker for v rooted at root. done closes when it exits.
	Start(v VM, root string, uid, gid int) (pid int, done <-chan struct{}, err error)
	// Adopt watches a process boatd did not start (after a boatd restart).
	Adopt(pid int, id string) <-chan struct{}
	Alive(pid int, id string) bool
	Kill(pid int)
	// TapFrames counts what v's VMM has sent to the network (resume.go).
	TapFrames(v VM) (uint64, error)
	// StartPager starts the pager of the VMM vmm (pager.go). It ends with that VMM.
	StartPager(v VM, root string, ws []pageRange, layers []*memLayer, cluster, uid, gid, vmm int) (pid int, err error)
}

type realProcs struct{ cfg Config }

func (p realProcs) Start(v VM, root string, uid, gid int) (int, <-chan struct{}, error) {
	vmDir := filepath.Dir(root)
	if p.cfg.Jailer != "" {
		vmDir = filepath.Dir(filepath.Dir(filepath.Dir(root))) // <vmdir>/<exec>/<id>/root
	}
	logf, err := os.OpenFile(filepath.Join(vmDir, "firecracker.log"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return 0, nil, err
	}
	defer logf.Close()
	exe := filepath.Base(p.cfg.Firecracker)
	var cmd *exec.Cmd
	if p.cfg.Jailer != "" {
		// The jailer re-creates these each launch and fails if they exist
		// (<exec>.pid too: "Failed to open file /firecracker.pid: File exists").
		for _, n := range []string{"dev", "run", exe, exe + ".pid"} {
			os.RemoveAll(filepath.Join(root, n))
		}
		argv := append([]string{p.cfg.Jailer}, jailerArgs(p.cfg, v, uid, gid, vmDir)...)
		if p.cfg.ksmFor(v.Team) {
			self, err := os.Executable()
			if err != nil {
				return 0, nil, err
			}
			argv = ksmArgv(self, argv)
		}
		cmd = exec.Command(argv[0], argv[1:]...)
	} else {
		// Dev/test mode: one shared uid, no chroot/cgroup; still in the VM's netns.
		args := []string{"--net=" + netnsPath(v.Index)}
		if uid != 0 {
			args = append(args, "--setuid", strconv.Itoa(uid), "--setgid", strconv.Itoa(gid))
		}
		args = append(args, "--", p.cfg.Firecracker, "--id", v.ID, "--api-sock", filepath.Join(root, apiSock))
		cmd = exec.Command("nsenter", args...)
		cmd.Dir = root
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stdout, cmd.Stderr = logf, logf
	if err := cmd.Start(); err != nil {
		return 0, nil, err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	if p.cfg.Jailer == "" {
		if p.cfg.UntrustedTenants {
			p.Kill(cmd.Process.Pid)
			<-exited
			return 0, nil, errors.New("untrustedTenants: refuses to start VM without jailer cgroup")
		}
		done := make(chan struct{})
		go func() { <-exited; close(done) }()
		setOOMScore(cmd.Process.Pid)
		return cmd.Process.Pid, done, nil
	}
	// --new-pid-ns: the jailer forks firecracker as pid 1 of a new pid
	// namespace, writes its host pid to <chroot>/<exe>.pid and exits.
	pid, err := waitPidFile(filepath.Join(root, exe+".pid"), exited)
	if err != nil {
		return 0, nil, err
	}
	if err := p.setIOMax(v.ID); err != nil {
		if p.cfg.UntrustedTenants {
			p.Kill(pid)
			return 0, nil, err
		}
		log.Printf("%v", err)
	}
	return pid, p.Adopt(pid, v.ID), nil
}

// setIOMax writes the VM cgroup's io.max. It is not a --cgroup flag because the
// jailer rejects values that contain "=". Under untrustedTenants, missing cgroup
// or stateDisk configuration or a failed io.max write returns an error so Start
// kills the spawned VMM instead of running it unthrottled.
func (p realProcs) setIOMax(id string) error {
	cg := ""
	if p.cfg.cgroupLimits && p.cfg.CgroupParent != "" && id != "" {
		cg = filepath.Join(cgroupRoot, p.cfg.CgroupParent, id)
	}
	lines, limited := p.cfg.ioMaxLines(0)
	if !limited {
		if p.cfg.UntrustedTenants {
			return fmt.Errorf("%s: io.max: untrustedTenants requires cgroup io.max limits (cgroup=%q disk=%q)", id, cg, p.cfg.stateDisk)
		}
		return nil
	}
	if cg == "" {
		return fmt.Errorf("%s: io.max: missing VM cgroup", id)
	}
	// Cgroup v2 updates one device rule per write; do not concatenate the lines.
	for _, val := range lines {
		if err := writeIOMaxFile(filepath.Join(cg, "io.max"), []byte(val), 0); err != nil {
			return fmt.Errorf("%s: io.max: %w", id, err)
		}
	}
	return nil
}

// ioMax is a VM's io.max line on stateDir's disk: ioMaxMBps / ioMaxIOPS, with writes capped
// at capWbps too if that is lower (0: no cap). limited: some value is not "max". "" without
// cgroup limits or a known disk.
func (c Config) ioMax(capWbps int64) (string, bool) {
	lines, limited := c.ioMaxLines(capWbps)
	if len(lines) == 1 {
		return lines[0], limited
	}
	return "", false
}

// writeIOMaxFile is replaceable in tests to model per-device cgroup updates.
var writeIOMaxFile = os.WriteFile

// ioMaxLines emits a separate cgroup rule for every underlying disk. On a multi-disk
// dm/RAID/LVM stateDir, ioMaxMBps/ioMaxIOPS thus apply per resolved physical disk, so a
// striped RAID0/LVM volume aggregates across members. The limit is deliberately not
// divided: asymmetric dm layouts (e.g. cow-root, where writes hit one backing device)
// would then get only a fraction of the intended ceiling.
func (c Config) ioMaxLines(capWbps int64) (lines []string, limited bool) {
	if !c.cgroupLimits || len(c.ioDisks()) == 0 {
		return nil, false
	}
	rb, wb := int64(c.IOMaxMBps)<<20, int64(c.IOMaxMBps)<<20
	if capWbps > 0 && (wb == 0 || capWbps < wb) {
		wb = capWbps
	}
	v := func(n int64) string {
		if n <= 0 {
			return "max"
		}
		limited = true
		return strconv.FormatInt(n, 10)
	}
	iops := int64(c.IOMaxIOPS)
	for _, disk := range c.ioDisks() {
		lines = append(lines, fmt.Sprintf("%s rbps=%s wbps=%s riops=%s wiops=%s", disk, v(rb), v(wb), v(iops), v(iops)))
	}
	return lines, limited
}

// jailerArgs: per-VM uid/gid, chroot, netns, new pid ns and a cgroup with
// memory/cpu/pids limits (when the controllers are delegated to us).
func jailerArgs(c Config, v VM, uid, gid int, vmDir string) []string {
	args := []string{"--id", v.ID, "--exec-file", c.Firecracker,
		"--uid", strconv.Itoa(uid), "--gid", strconv.Itoa(gid),
		"--chroot-base-dir", vmDir, "--netns", netnsPath(v.Index), "--new-pid-ns", "--cgroup-version", "2"}
	if c.CgroupParent != "" {
		args = append(args, "--parent-cgroup", c.CgroupParent)
	}
	if c.cgroupLimits {
		// Host page cache of the VM's disk writes is charged here too. With RAM + overhead
		// as a hard max, a guest writing fast pinned the cgroup at the limit and was
		// sometimes OOM-killed (boat-e2e 41379327901). memory.high reclaims and throttles
		// from RAM + overhead; the hard max leaves vmPageCacheMiB on top for dirty pages.
		high, hard := c.memLimits(v)
		args = append(args,
			"--cgroup", fmt.Sprintf("memory.high=%d", high),
			"--cgroup", fmt.Sprintf("memory.max=%d", hard),
			"--cgroup", fmt.Sprintf("cpu.max=%d 100000", (v.VCPU+1)*100000), // vCPUs + 1 for the VMM threads
			"--cgroup", "pids.max=256")
		if v.Spare {
			args = append(args, "--cgroup", "cpu.weight="+spareCPUWeight)
		}
	}
	args = append(args, c.JailerArgs...)
	return append(args, "--", "--api-sock", "/"+apiSock)
}

// pollBackoff doubles a polling interval from start up to max.
type pollBackoff struct {
	cur, max time.Duration
}

func newPollBackoff(start, max time.Duration) *pollBackoff {
	return &pollBackoff{cur: start, max: max}
}

func (b *pollBackoff) next() time.Duration {
	d := b.cur
	if b.cur < b.max {
		b.cur *= 2
		if b.cur > b.max {
			b.cur = b.max
		}
	}
	return d
}

// procExitBackoff steps fast polling for process exit detection (~1-2ms latency,
// capped at 50ms) when pidfd is unavailable.
var procExitBackoff = []time.Duration{
	1 * time.Millisecond,
	2 * time.Millisecond,
	5 * time.Millisecond,
	10 * time.Millisecond,
	25 * time.Millisecond,
	50 * time.Millisecond,
}

func procExitStep(i int) time.Duration {
	if i >= len(procExitBackoff) {
		return procExitBackoff[len(procExitBackoff)-1]
	}
	return procExitBackoff[i]
}

func waitPidFile(path string, exited <-chan error) (int, error) {
	deadline := time.Now().Add(10 * time.Second)
	bo := newPollBackoff(time.Millisecond, 10*time.Millisecond)
	for time.Now().Before(deadline) {
		if pid := readPidFile(path); pid > 0 {
			return pid, nil
		}
		rem := time.Until(deadline)
		if rem <= 0 {
			break
		}
		timer := time.NewTimer(min(bo.next(), rem))
		select {
		case err := <-exited:
			timer.Stop()
			if err != nil {
				return 0, fmt.Errorf("jailer: %w (see firecracker.log)", err)
			}
			exited = nil // exited cleanly; the pid file is (about to be) there
		case <-timer.C:
		}
	}
	return 0, fmt.Errorf("jailer wrote no pid file %s", path)
}

// vmOOMScoreAdj: boatd.service runs at OOMScoreAdjust=-900 and children inherit
// it. Under memory pressure a VM must die before boatd or the host.
const vmOOMScoreAdj = "500"

func setOOMScore(pid int) {
	if err := os.WriteFile(fmt.Sprintf("/proc/%d/oom_score_adj", pid), []byte(vmOOMScoreAdj), 0); err != nil {
		log.Printf("pid %d: oom_score_adj: %v", pid, err)
	}
}

func (p realProcs) Adopt(pid int, id string) <-chan struct{} {
	setOOMScore(pid) // also re-applied to VMs a restarted boatd takes over
	alive := func() bool { return p.Alive(pid, id) }
	if done, ok := adoptPidfd(pid, alive); ok {
		return done
	}
	return adoptPoll(alive)
}

func adoptPoll(alive func() bool) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; alive(); i++ {
			time.Sleep(procExitStep(i))
		}
	}()
	return done
}

// Alive: pid exists and its cmdline names this VM (guards against pid reuse).
func (realProcs) Alive(pid int, id string) bool {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err != nil {
		return false
	}
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	return err == nil && cmdlineAlive(b, stat, id)
}

// cmdlineAlive judges /proc/<pid>/{cmdline,stat}. An empty cmdline is not death:
// it is also what a process shows mid-exec, between the old image and the new
// one's arguments, and the jailer's child is exactly there when Start polls it.
// Treating that as an exit marked healthy VMs stopped. Only a zombie or a dead
// process counts (its stat state is Z, X or x).
func cmdlineAlive(cmdline, stat []byte, id string) bool {
	if len(cmdline) > 0 {
		return bytes.Contains(cmdline, []byte("\x00"+id+"\x00"))
	}
	// stat is "pid (comm) S ...": comm may hold spaces and parens, so use the last ')'.
	i := bytes.LastIndexByte(stat, ')')
	if i < 0 || i+2 >= len(stat) {
		return false
	}
	switch stat[i+2] {
	case 'Z', 'X', 'x':
		return false
	}
	return true
}

func (realProcs) Kill(pid int) { syscall.Kill(pid, syscall.SIGKILL) }

// waitSock waits until the API socket accepts, or the process dies.
func waitSock(path string, done <-chan struct{}, d time.Duration) error {
	deadline := time.Now().Add(d)
	bo := newPollBackoff(time.Millisecond, 20*time.Millisecond)
	for time.Now().Before(deadline) {
		if c, err := dialJail(context.Background(), path); err == nil {
			c.Close()
			return nil
		}
		rem := time.Until(deadline)
		if rem <= 0 {
			break
		}
		timer := time.NewTimer(min(bo.next(), rem))
		select {
		case <-done:
			timer.Stop()
			return fmt.Errorf("firecracker exited during startup (see firecracker.log)")
		case <-timer.C:
		}
	}
	return fmt.Errorf("firecracker API socket %s not ready after %s", path, d)
}
