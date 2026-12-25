package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

const (
	rndAddEntropy          = 0x40085203 // _IOW('R', 0x03, int[2])
	rndReseedCRNG          = 0x5207     // _IO('R', 0x07)
	entropyMin, entropyMax = 32, 4096
)

var (
	randomDev = "/dev/random"
	// A reseed arms exactly one set_identity. A snapshot captures the parent's disarmed
	// state, so every restored child needs a fresh reseed first.
	reseedMu  sync.Mutex
	reseedArm struct {
		armed      bool
		generation any
	}
	sshAuthConfigs = []string{"/etc/boat/ssh-auth.json", "/etc/boat/ssh-authorize.json"}
	sshdConfig     = "/etc/ssh/sshd_config"
)

func failf(code, format string, a ...any) error { return &opError{fmt.Sprintf(format, a...), code} }

// creditEntropy adds data to the kernel pool, then forces a CRNG reseed (needs root).
var creditEntropy = func(data []byte) error {
	f, err := os.OpenFile(randomDev, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	var info struct { // struct rand_pool_info
		bits, size int32
		buf        [entropyMax]byte
	}
	info.bits, info.size = int32(len(data)*8), int32(len(data))
	copy(info.buf[:], data)
	fd := int(f.Fd())
	if err := ioctl(fd, rndAddEntropy, unsafe.Pointer(&info)); err != nil {
		return err
	}
	return ioctl(fd, rndReseedCRNG, nil)
}

func opReseed(req request, send sendFunc) error {
	data, err := b64d(req["entropy_b64"])
	if err != nil {
		return err
	}
	if len(data) < entropyMin || len(data) > entropyMax {
		return failf(codeInvalid, "entropy must be %d..%d bytes", entropyMin, entropyMax)
	}
	if err := creditEntropy(data); err != nil {
		return failf("", "reseed: %s", pyOSError(err))
	}
	reseedMu.Lock()
	reseedArm.armed, reseedArm.generation = true, req["generation"]
	reseedMu.Unlock()
	return send(object{"ok": true, "bytes": len(data)})
}

// takeReseed consumes the pending reseed, or refuses: new keys need fresh host entropy.
func takeReseed(generation any) error {
	reseedMu.Lock()
	defer reseedMu.Unlock()
	if !reseedArm.armed {
		return failf("conflict", "reseed required before set_identity (no fresh entropy since the last restore/set_identity)")
	}
	if generation != nil && !reflect.DeepEqual(generation, reseedArm.generation) {
		return failf(codeInvalid, "reseed generation %s != set_identity generation %s",
			pyRepr(reseedArm.generation), pyRepr(generation))
	}
	reseedArm.armed, reseedArm.generation = false, nil
	return nil
}

func newMachineID() error {
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil { // getrandom(2): no state of ours survives a fork
		return err
	}
	id[6], id[8] = id[6]&0x0f|0x40, id[8]&0x3f|0x80 // a version 4 UUID, as systemd makes
	return writeAtomic(etcDir+"/machine-id", hex.EncodeToString(id)+"\n", 0o444)
}

func newHostKeys() error { return regenerateHostKeys(etcDir + "/ssh") }

func syncPath(path string, mode os.FileMode) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if mode != 0 {
		if err := f.Chmod(mode); err != nil {
			return err
		}
	}
	return f.Sync()
}

// makeHostKey stages one key pair. No RSA: its keygen costs a random 0.1-1 s per fork.
func makeHostKey(path, keyType string) error {
	if err := mustRun("ssh-keygen", "-q", "-t", keyType, "-N", "", "-f", path); err != nil {
		return err
	}
	if err := syncPath(path, 0o600); err != nil {
		return err
	}
	return syncPath(path+".pub", 0o644)
}

// regenerateHostKeys replaces every host key. All pairs are staged before any is
// published, so a failed keygen keeps the old ones.
func regenerateHostKeys(dir string) error {
	staging, err := os.MkdirTemp(dir, ".boat-host-keys-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	var names []string
	var steps []func() error
	for _, t := range hostKeyTypes {
		name := "ssh_host_" + t + "_key"
		names = append(names, name, name+".pub")
		steps = append(steps, func() error { return makeHostKey(filepath.Join(staging, name), t) })
	}
	if err := parallel(steps...); err != nil {
		return err
	}
	for _, name := range names {
		if err := os.Rename(filepath.Join(staging, name), filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "ssh_host_") && !slices.Contains(names, e.Name()) {
			if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
				return err
			}
		}
	}
	return syncPath(dir, 0)
}

func hasManagedSSHPolicy() bool {
	for _, p := range sshAuthConfigs {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	f, err := os.Open(sshdConfig)
	if err != nil {
		return false
	}
	defer f.Close()
	head, _ := io.ReadAll(io.LimitReader(f, 64))
	return bytes.HasPrefix(head, []byte("# Managed online authority"))
}

// restartSSH never queues an async `--no-block` restart: boatd installs the SSH policy
// right after set_identity replies, and an overlapping restart job can kill sshd
// mid-verification. It restarts an active sshd, or revives a failed standalone one when
// online SSH authority does not manage it.
func restartSSH() {
	const unit = "ssh.service"
	if succeeds("systemctl", "is-active", "--quiet", unit) {
		succeeds("systemctl", "restart", unit)
	} else if !hasManagedSSHPolicy() {
		// try-restart does nothing to a stopped unit, but restarts one that is still
		// starting: at boot, sshd may have read the old keys already.
		verb := "try-restart"
		if succeeds("systemctl", "is-failed", "--quiet", unit) {
			verb = "restart"
		}
		succeeds("systemctl", verb, unit)
	}
}

func signalName(s syscall.Signal) string {
	if n, ok := signalNames[int(s)]; ok {
		return n
	}
	return fmt.Sprintf("SIG%d", int(s))
}

// signalNames are the signals Python names, which are the ones on the wire.
var signalNames = map[int]string{1: "SIGHUP", 2: "SIGINT", 3: "SIGQUIT", 4: "SIGILL", 5: "SIGTRAP",
	6: "SIGABRT", 7: "SIGBUS", 8: "SIGFPE", 9: "SIGKILL", 10: "SIGUSR1", 11: "SIGSEGV", 12: "SIGUSR2",
	13: "SIGPIPE", 14: "SIGALRM", 15: "SIGTERM", 16: "SIGSTKFLT", 17: "SIGCHLD", 18: "SIGCONT",
	19: "SIGSTOP", 20: "SIGTSTP", 21: "SIGTTIN", 22: "SIGTTOU", 23: "SIGURG", 24: "SIGXCPU",
	25: "SIGXFSZ", 26: "SIGVTALRM", 27: "SIGPROF", 28: "SIGWINCH", 29: "SIGIO", 30: "SIGPWR",
	31: "SIGSYS", 34: "SIGRTMIN", 64: "SIGRTMAX"}
