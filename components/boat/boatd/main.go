// Command boatd is the privileged Firecracker VM manager behind boat-api.
// It serves an internal HTTP+JSON API on a unix socket; see ../PROTOCOL.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const version = "0.1.0"

func main() {
	if len(os.Args) > 3 && os.Args[1] == ksmExecArg { // before flag parsing: argv belongs to the jailer
		log.Fatal(ksmExec(os.Args[3:]))
	}
	if len(os.Args) > 2 && os.Args[1] == pagerArg {
		if err := runPager(os.Args[2:]); err != nil {
			log.Fatalf("pager of %s: %v", os.Args[2], err)
		}
		return
	}
	cfgPath := flag.String("config", "/etc/boat/boatd.json", "config file")
	showVersion := flag.Bool("version", false, "print version")
	measure := flag.Bool("measure-disk", false, "measure stateDir's disk once for ioCost, write stateDir/"+ioCostModelFile+" and exit")
	retention := flag.Int("usage-retention-days", 0, "fold usage.jsonl intervals older than this many days into daily aggregates (0 = the config's usageRetentionDays, default 400; negative = never)")
	flag.Parse()
	usageRetentionOverride = *retention
	if *showVersion {
		fmt.Println(version)
		return
	}
	if *measure {
		c, err := readConfig(*cfgPath)
		if err == nil {
			err = measureDisk(c)
		}
		if err != nil {
			log.Fatalf("boatd -measure-disk: %v", err)
		}
		return
	}
	if err := serve(*cfgPath); err != nil {
		log.Printf("boatd: %v", err)
		if errors.Is(err, errBadConfig) {
			os.Exit(exConfig) // systemd: RestartPreventExitStatus, no restart loop on a config it will refuse again
		}
		os.Exit(1)
	}
}

// errBadConfig: boatd refuses this config; restarting will not help. exConfig is EX_CONFIG,
// the status the NixOS unit does not restart on.
var errBadConfig = errors.New("config refused")

const exConfig = 78

// usageRetentionOverride is the -usage-retention-days flag; 0 = unset.
var usageRetentionOverride int

func serve(cfgPath string) error {
	cfg, err := loadConfig(cfgPath)
	if err != nil {
		return fmt.Errorf("%w: %w", errBadConfig, err)
	}
	if usageRetentionOverride != 0 {
		cfg.UsageRetentionDays = usageRetentionOverride
	}
	log.Printf("boatd %s starting: bridge %s, stateDir %s", version, cfg.Bridge, cfg.StateDir)
	if cfg.UntrustedTenants {
		if err := hostHardened("/sys", "/proc/sys", cfg); err != nil {
			return fmt.Errorf("untrustedTenants: %w", err)
		}
	}
	if err := lookupRoutesGroup(&cfg); err != nil {
		return err
	}
	if err := setupUplink(&cfg, execRunner, "/proc/net/route", "/sys/class/net"); err != nil {
		if cfg.UntrustedTenants {
			return fmt.Errorf("untrustedTenants: %w", err)
		}
		log.Printf("%v", err)
	}
	if err := setupBridge(cfg, execRunner); err != nil {
		return fmt.Errorf("bridge: %w", err)
	}
	if err := setupCgroups(&cfg); err != nil {
		return err
	}
	if cfg.HostDirtyRatio > 0 {
		if err := os.WriteFile("/proc/sys/vm/dirty_ratio", []byte(strconv.Itoa(cfg.HostDirtyRatio)), 0); err != nil {
			log.Printf("vm.dirty_ratio: %v", err)
		}
	}
	log.Printf("cgroups: parent %q, limits %v", cfg.CgroupParent, cfg.cgroupLimits)
	m, err := newManager(cfg, execRunner, realProcs{cfg})
	if err != nil {
		return err
	}
	if err := m.syncNet(); err != nil {
		return fmt.Errorf("firewall rules not loaded, refusing to start: %w", err)
	}
	m.resumeAll(context.Background())
	ln, err := listenSocket(cfg)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go m.cpuTrace(ctx.Done())
	go m.usage.buildIndex()
	go func() {
		m.compactUsage()
		t := time.NewTicker(ledgerCompactEvery)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				m.compactUsage()
			}
		}
	}()
	go func() {
		t := time.NewTicker(time.Duration(cfg.ReapS) * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				m.reap(ctx)
				m.tidy()
			}
		}
	}()
	go func() {
		pressureTick := 0
		t := time.NewTicker(logRotateEvery)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				m.rotateLogs()
				m.flushDirty()
				if pressureTick++; pressureTick%pressureEvery == 0 {
					m.memoryPressure(ctx)
				}
			}
		}
	}()
	m.ensureWarm(ctx, cfg.DefaultImage, cfg.DefaultSize)
	srv := &http.Server{Handler: m.routes(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(c)
	}()
	log.Printf("boatd %s listening on %s (%d VMs)", version, cfg.Socket, len(m.list("")))
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	// The unit (KillMode=mixed) kills the whole cgroup once we exit, so
	// snapshot every running VM first; they resume on the next start.
	m.closeSpares()
	m.stopAll(context.Background(), shutdownReason)
	return nil
}

// Cgroup paths and disk resolvers are replaceable in tests.
var (
	cgroupRoot   = "/sys/fs/cgroup"
	stateDiskFn  = stateDisk
	stateDisksFn = stateDisks
)

// setupCgroups enables memory/pids/cpu/io for the per-VM children of cgroupParent (or
// a legacy --parent-cgroup in jailerArgs). A VM without them can take the host's
// memory, so this fails boatd's start unless cgroupsOptional says limits may be absent.
// Under untrustedTenants, +io, a resolvable stateDisk, and any configured ioCostModel
// are mandatory (fail-closed).
func setupCgroups(c *Config) error {
	if c.Jailer == "" {
		if c.UntrustedTenants {
			return errors.New("cgroups: untrustedTenants requires jailer")
		}
		return nil
	}
	if i := slices.Index(c.JailerArgs, "--parent-cgroup"); i >= 0 && i+1 < len(c.JailerArgs) {
		c.CgroupParent = c.JailerArgs[i+1]
		c.JailerArgs = slices.Delete(slices.Clone(c.JailerArgs), i, i+2)
	}
	if err := delegateCgroups(c); err != nil {
		if !c.CgroupsOptional || c.UntrustedTenants {
			return fmt.Errorf("cgroups: %w (VMs would run without limits; cgroupsOptional allows that)", err)
		}
		log.Printf("cgroups: %v; VMs run without limits", err)
		return nil
	}
	c.cgroupLimits = true
	if err := setParentMemCeiling(c); err != nil {
		return fmt.Errorf("cgroups: %w", err)
	}
	// Preserve legacy single-disk test overrides, including an unresolved disk.
	if reflect.ValueOf(stateDisksFn).Pointer() == reflect.ValueOf(stateDisks).Pointer() &&
		reflect.ValueOf(stateDiskFn).Pointer() != reflect.ValueOf(stateDisk).Pointer() {
		c.stateDisks = nil
		if disk := stateDiskFn(c.StateDir); disk != "" {
			c.stateDisks = []string{disk}
		}
	} else {
		c.stateDisks = stateDisksFn(c.StateDir)
	}
	c.stateDisk = ""
	if len(c.stateDisks) == 1 {
		c.stateDisk = c.stateDisks[0]
	}
	if c.UntrustedTenants && len(c.ioDisks()) == 0 {
		return errors.New("cgroups: untrustedTenants requires a resolvable block device for stateDir")
	}
	if c.IOCost && c.IOCostModel == "" {
		log.Printf("cgroups: ioCost: no ioCostModel, iocost left off (the kernel's default model throttles a fast disk); run `%s`", measureCmd)
	} else if c.IOCost {
		for _, disk := range c.ioDisks() {
			if err := enableIOCost(cgroupRoot, disk, c.IOCostModel, c.IOCostQoS); err != nil {
				if c.UntrustedTenants && c.IOCostModel != "" {
					return fmt.Errorf("cgroups: ioCost: %w", err)
				}
				log.Printf("cgroups: ioCost: %v (VMs share the disk first come, first served; io.max still applies)", err)
			}
		}
	}
	return nil
}

// enableIOCost turns on blk-iocost for dev. Without it (or BFQ) io.weight does nothing
// on a disk with the none scheduler, which NVMe uses: io.max is then the only control.
// model (ioCostModel) is the disk's measured capacity; without one the kernel's default
// for an SSD (about 8.5k rand IOPS) throttles a fast disk for everyone (run 42749629578).
func enableIOCost(root, dev, model, qos string) error {
	if dev == "" {
		return errors.New("stateDir's disk unknown")
	}
	if model != "" {
		if err := os.WriteFile(filepath.Join(root, "io.cost.model"), []byte(dev+" ctrl=user model=linear "+model), 0o600); err != nil {
			return fmt.Errorf("io.cost.model: %w", err)
		}
	}
	q := dev + " enable=1"
	if qos != "" {
		q += " ctrl=user " + qos
	}
	return os.WriteFile(filepath.Join(root, "io.cost.qos"), []byte(q), 0o600)
}

func delegateCgroups(c *Config) error {
	if c.CgroupParent == "" {
		return errors.New("no cgroup parent")
	}
	// The parent lives outside boatd's unit: a crash of boatd then kills neither
	// the VMs nor their memory (KillMode=mixed kills only the unit's cgroup), and
	// the next boatd re-adopts them. Every ancestor must enable the controllers.
	dir := cgroupRoot
	for _, part := range strings.Split(strings.Trim(c.CgroupParent, "/"), "/") {
		if err := enableControllers(dir, c.UntrustedTenants); err != nil {
			return fmt.Errorf("%s: %w", dir, err)
		}
		dir = filepath.Join(dir, part)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := enableControllers(dir, c.UntrustedTenants); err != nil {
		return fmt.Errorf("%s: %w", dir, err)
	}
	return nil
}

// enableControllers: io is optional unless requireIO (untrustedTenants) is set;
// memory/pids/cpu are always required.
func enableControllers(dir string, requireIO bool) error {
	ctl := filepath.Join(dir, "cgroup.subtree_control")
	if err := os.WriteFile(ctl, []byte("+memory +pids +cpu"), 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(ctl, []byte("+io"), 0o600); err != nil {
		if requireIO {
			return fmt.Errorf("io controller: %w", err)
		}
		log.Printf("cgroups: %s: no io controller: %v", dir, err)
		return nil
	}
	if requireIO {
		b, err := os.ReadFile(ctl)
		if err != nil {
			return fmt.Errorf("io controller verify: %w", err)
		}
		hasIO := false
		for _, f := range strings.Fields(string(b)) {
			if f == "io" || f == "+io" {
				hasIO = true
				break
			}
		}
		if !hasIO {
			return errors.New("io controller not active in cgroup.subtree_control")
		}
	}
	return nil
}

func linuxDevID(dev uint64) string {
	maj := ((dev >> 8) & 0xfff) | ((dev >> 32) &^ 0xfff)
	min := (dev & 0xff) | ((dev >> 12) & 0xffffff00)
	return fmt.Sprintf("%d:%d", maj, min)
}

func mountSource(mountinfoPath, dir string) string {
	b, err := os.ReadFile(mountinfoPath)
	if err != nil {
		return ""
	}
	best, source := "", ""
	for _, l := range strings.Split(string(b), "\n") {
		pre, post, ok := strings.Cut(l, " - ")
		f, g := strings.Fields(pre), strings.Fields(post)
		if !ok || len(f) < 5 || len(g) < 2 {
			continue
		}
		if mp := f[4]; (dir == mp || mp == "/" || strings.HasPrefix(dir, mp+"/")) && len(mp) >= len(best) {
			src := g[1]
			if i := strings.IndexByte(src, '['); i > 0 {
				src = src[:i]
			}
			best, source = mp, src
		}
	}
	return source
}

// resolveBlockDisk preserves the single-disk interface for callers requiring one device.
func resolveBlockDisk(sysBlockRoot, devID string, statFn func(string) (string, error)) string {
	disks := resolveBlockDisks(sysBlockRoot, devID, statFn)
	if len(disks) == 1 {
		return disks[0]
	}
	return ""
}

// resolveBlockDisks follows every backing device. An incomplete topology fails closed.
func resolveBlockDisks(sysBlockRoot, devID string, statFn func(string) (string, error)) []string {
	return resolveBlockDisksDepth(sysBlockRoot, devID, statFn, 0)
}

func resolveBlockDisksDepth(sysBlockRoot, devID string, statFn func(string) (string, error), depth int) []string {
	id := strings.TrimSpace(devID)
	if depth >= 8 || id == "" {
		return nil
	}
	real, err := filepath.EvalSymlinks(filepath.Join(sysBlockRoot, id))
	if err != nil {
		return nil
	}
	if _, err := os.Stat(filepath.Join(real, "partition")); err == nil {
		parent, err := os.ReadFile(filepath.Join(filepath.Dir(real), "dev"))
		if err != nil {
			return nil
		}
		return resolveBlockDisksDepth(sysBlockRoot, string(parent), statFn, depth+1)
	}
	if _, err := os.Stat(filepath.Join(real, "loop")); err == nil {
		b, err := os.ReadFile(filepath.Join(real, "loop", "backing_file"))
		backing := strings.TrimRight(string(b), "\r\n")
		if err != nil || backing == "" {
			return nil
		}
		// Buffered loop writes run on root-cgroup kthreads; throttle the loop itself.
		dio, err := os.ReadFile(filepath.Join(real, "loop", "dio"))
		if err != nil || strings.TrimSpace(string(dio)) != "1" {
			return []string{id}
		}
		if statFn == nil {
			return nil
		}
		next, err := statFn(backing)
		if err != nil {
			return nil
		}
		return resolveBlockDisksDepth(sysBlockRoot, next, statFn, depth+1)
	}
	entries, err := os.ReadDir(filepath.Join(real, "slaves"))
	if err == nil && len(entries) > 0 {
		var disks []string
		for _, entry := range entries {
			b, err := os.ReadFile(filepath.Join(real, "slaves", entry.Name(), "dev"))
			if err != nil {
				return nil
			}
			resolved := resolveBlockDisksDepth(sysBlockRoot, string(b), statFn, depth+1)
			if len(resolved) == 0 {
				return nil
			}
			disks = append(disks, resolved...)
		}
		slices.Sort(disks)
		return slices.Compact(disks)
	}
	// A failed slaves read must never turn a virtual device into a physical disk.
	if err != nil && !os.IsNotExist(err) {
		return nil
	}
	for _, kind := range []string{"dm", "md"} {
		if _, err := os.Stat(filepath.Join(real, kind)); err == nil {
			return nil
		}
	}
	return []string{id}
}

// stateDisk returns "major:minor" of the whole disk under dir, as io.max wants
// it ("" if unknown): btrfs's st_dev is anonymous, so go through the mount source,
// then unwrap partitions, loop backing files, and single-disk dm/LVM slaves.
func stateDisk(dir string) string {
	disks := stateDisks(dir)
	if len(disks) == 1 {
		return disks[0]
	}
	return ""
}

// stateDisks resolves all whole disks beneath the state directory's mount.
func stateDisks(dir string) []string {
	const (
		mountinfoPath = "/proc/self/mountinfo"
		sysBlockRoot  = "/sys/dev/block"
	)
	source := mountSource(mountinfoPath, dir)
	var st syscall.Stat_t
	if source == "" || syscall.Stat(source, &st) != nil {
		return nil
	}
	id := linuxDevID(uint64(st.Rdev))
	return resolveBlockDisks(sysBlockRoot, id, func(backing string) (string, error) {
		var bst syscall.Stat_t
		if err := syscall.Stat(backing, &bst); err != nil {
			return "", err
		}
		devID := linuxDevID(uint64(bst.Dev))
		if _, err := os.Stat(filepath.Join(sysBlockRoot, devID)); err == nil {
			return devID, nil
		}
		// Anonymous virtual superblock (e.g. loop file stored on btrfs): check mount source.
		if src := mountSource(mountinfoPath, backing); src != "" && syscall.Stat(src, &bst) == nil {
			return linuxDevID(uint64(bst.Rdev)), nil
		}
		return devID, nil
	})
}

// hostHardened checks what only the kernel command line and sysctls can give. SMT
// shares a core's caches and buffers between guests; KSM merges their pages.
func hostHardened(sys, procSys string, c Config) error {
	if b, err := os.ReadFile(filepath.Join(sys, "devices/system/cpu/smt/control")); err == nil && strings.TrimSpace(string(b)) == "on" {
		return errors.New("SMT is on: boot with nosmt=force")
	}
	if b, err := os.ReadFile(filepath.Join(sys, "kernel/mm/ksm/run")); err == nil && strings.TrimSpace(string(b)) != "0" {
		return errors.New("KSM is running: echo 0 >/sys/kernel/mm/ksm/run")
	}
	return ioUringClosed(procSys, c)
}

// ioUringClosed: io_uring is host kernel attack surface. Off for everyone (2), or open
// only to CAP_SYS_ADMIN and kernel.io_uring_group (1), which must then be jailGid, the
// gid only jailed VMMs run with (their Async disk engine); none (-1) is fine too.
func ioUringClosed(procSys string, c Config) error {
	b, err := os.ReadFile(filepath.Join(procSys, "kernel/io_uring_disabled"))
	if err != nil {
		return errors.New("kernel has no kernel.io_uring_disabled (Linux < 6.6): io_uring is open to every process")
	}
	switch strings.TrimSpace(string(b)) {
	case "2":
		return nil
	case "1":
		g, err := os.ReadFile(filepath.Join(procSys, "kernel/io_uring_group"))
		gid := strings.TrimSpace(string(g))
		if err == nil && (gid == "-1" || (c.JailGID > 0 && gid == strconv.Itoa(c.JailGID))) {
			return nil
		}
		return fmt.Errorf("kernel.io_uring_group is %q, want jailGid (%d): other processes in that group can use io_uring", gid, c.JailGID)
	}
	return errors.New("io_uring is open to every process: set kernel.io_uring_disabled to 1 (with kernel.io_uring_group = jailGid) or 2")
}

// listenSocket: mode 0660, group socketGroup (boat-api's), so only root and
// that group can drive boatd.
func listenSocket(cfg Config) (net.Listener, error) {
	if err := os.MkdirAll(filepath.Dir(cfg.Socket), 0o755); err != nil {
		return nil, err
	}
	os.Remove(cfg.Socket)
	old := syscall.Umask(0o117)
	ln, err := net.Listen("unix", cfg.Socket)
	syscall.Umask(old)
	if err != nil {
		return nil, err
	}
	if cfg.SocketGroup != "" {
		g, err := user.LookupGroup(cfg.SocketGroup)
		if err != nil {
			ln.Close()
			return nil, err
		}
		gid, _ := strconv.Atoi(g.Gid)
		if err := os.Chown(cfg.Socket, 0, gid); err != nil {
			ln.Close()
			return nil, err
		}
	}
	return ln, os.Chmod(cfg.Socket, 0o660)
}
