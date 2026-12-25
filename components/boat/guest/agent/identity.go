package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"math"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

var (
	etcDir       = "/etc"
	hostKeyTypes = []string{"ed25519", "ecdsa"} // keep in sync with rootfs sshd HostKey lines
)

// identity is also the format of identity.json; optional values are null when absent.
type identity struct {
	Hostname string   `json:"hostname"`
	IPv4     string   `json:"ipv4_cidr"`
	Gateway  string   `json:"gw"`
	MAC      string   `json:"mac"`
	IPv6     string   `json:"ipv6_cidr"`
	Gateway6 string   `json:"ipv6_gw"`
	DNS      []string `json:"dns"`
}

// MarshalJSON writes absent values as null, as identity.json always had them.
func (id identity) MarshalJSON() ([]byte, error) {
	opt := func(s string) any {
		if s == "" {
			return nil
		}
		return s
	}
	return json.Marshal(object{"hostname": id.Hostname, "ipv4_cidr": id.IPv4, "gw": id.Gateway, "mac": opt(id.MAC),
		"ipv6_cidr": opt(id.IPv6), "ipv6_gw": opt(id.Gateway6), "dns": id.DNS})
}

func validHostname(s string) bool {
	return isToken(s, 1, 63) && !strings.Contains(s, "_") && isAlnum(s[0]) && isAlnum(s[len(s)-1])
}

func validMAC(s string) bool {
	parts := strings.Split(s, ":")
	for _, p := range parts {
		if len(p) != 2 || strings.Trim(p, "0123456789abcdefABCDEF") != "" {
			return false
		}
	}
	return len(parts) == 6
}

func validAddr(s string, bits int) bool { // bits 0: either family
	a, err := netip.ParseAddr(s)
	return err == nil && a.Zone() == "" && (bits == 0 || a.BitLen() == bits)
}

func validInterface(s string, bits int) bool {
	addr, mask, hasMask := strings.Cut(s, "/")
	if !validAddr(addr, bits) {
		return false
	}
	p, err := netip.ParsePrefix(s)
	return !hasMask || err == nil && p.IsValid() && mask != ""
}

func parseIdentity(req request) (*identity, error) {
	id := &identity{}
	host, ok := req["hostname"].(string)
	if !ok || !validHostname(host) {
		return nil, &opError{"bad hostname", codeInvalid}
	}
	id.Hostname = host
	id.IPv4, _ = req["ipv4_cidr"].(string)
	id.Gateway, _ = req["gw"].(string)
	id.IPv6, _ = req["ipv6_cidr"].(string)
	id.Gateway6, _ = req["ipv6_gw"].(string)
	id.MAC, _ = req["mac"].(string)
	id.DNS = []string{}
	list, isList := req["dns"].([]any)
	if one, ok := req["dns"].(string); ok && one != "" {
		list, isList = []any{one}, true
	}
	bad := func(v any) error { return &opError{"bad address: " + pyRepr(v), codeInvalid} }
	if truthy(req["dns"]) && !isList {
		return nil, bad(req["dns"])
	}
	for _, d := range list {
		s, _ := d.(string)
		if !validAddr(s, 0) {
			return nil, bad(d)
		}
		id.DNS = append(id.DNS, s)
	}
	switch {
	case !validInterface(id.IPv4, 32):
		return nil, bad(req["ipv4_cidr"])
	case !validAddr(id.Gateway, 32):
		return nil, bad(req["gw"])
	case truthy(req["ipv6_cidr"]) && !validInterface(id.IPv6, 128):
		return nil, bad(req["ipv6_cidr"])
	case truthy(req["ipv6_gw"]) && !validAddr(id.Gateway6, 128):
		return nil, bad(req["ipv6_gw"])
	case truthy(req["mac"]) && !validMAC(id.MAC):
		return nil, &opError{"bad mac", codeInvalid}
	}
	return id, nil
}

// wantsSSHRestart reads the two flags by which boatd takes sshd over itself.
func wantsSSHRestart(req request) (bool, error) {
	restart := true
	for _, flag := range []string{"defer_ssh_restart", "skip_ssh_restart"} {
		v, isBool := req[flag].(bool)
		if req[flag] != nil && !isBool {
			return false, &opError{flag + " must be a boolean", codeInvalid}
		}
		restart = restart && !v
	}
	return restart, nil
}

// ipSteps are the `ip` commands that give dev its address, one per line.
func (id *identity) ipSteps(dev string) [][]string {
	var s [][]string
	add := func(argv ...string) { s = append(s, argv) }
	if id.MAC != "" {
		add("link", "set", dev, "down")
		add("link", "set", dev, "address", id.MAC)
	}
	add("link", "set", dev, "up")
	add("-4", "addr", "flush", "dev", dev)
	add("addr", "add", id.IPv4, "dev", dev)
	add("route", "replace", "default", "via", id.Gateway, "dev", dev)
	if id.IPv6 != "" {
		add("-6", "addr", "flush", "dev", dev, "scope", "global")
		add("-6", "addr", "add", id.IPv6, "dev", dev)
		if id.Gateway6 != "" {
			add("-6", "route", "replace", "default", "via", id.Gateway6, "dev", dev)
		}
	}
	return s
}

// ipBatch is ipSteps for one `ip -batch` process, which takes no family option per line.
func (id *identity) ipBatch(dev string) string {
	text := ""
	for _, argv := range id.ipSteps(dev) {
		line := strings.Join(argv, " ")
		switch {
		case strings.HasPrefix(line, "-4 addr flush"):
			line = "addr flush dev " + dev + " to 0.0.0.0/0"
		case strings.HasPrefix(line, "-6 addr flush"):
			line = "addr flush dev " + dev + " to ::/0 scope global"
		case strings.HasPrefix(line, "-6 route replace default"):
			line = "route replace ::/0 via " + id.Gateway6 + " dev " + dev
		}
		text += strings.TrimPrefix(line, "-6 ") + "\n"
	}
	return text
}

func (id *identity) configureLink() error {
	code, _, _, err := runCmd(id.ipBatch(iface), "ip", "-force", "-batch", "-")
	if err != nil || code == 0 {
		return err
	}
	for _, argv := range id.ipSteps(iface) {
		if err := mustRun(append([]string{"ip"}, argv...)...); err != nil {
			return err
		}
	}
	return nil
}

func (id *identity) writeNetFiles() error {
	if len(id.DNS) > 0 {
		text := "nameserver " + strings.Join(id.DNS, "\nnameserver ") + "\n"
		if err := writeAtomic(etcDir+"/resolv.conf", text, 0o644); err != nil {
			return err
		}
	}
	if err := writeAtomic(etcDir+"/hostname", id.Hostname+"\n", 0o644); err != nil {
		return err
	}
	return writeAtomic(etcDir+"/hosts", "127.0.0.1 localhost\n127.0.1.1 "+id.Hostname+
		"\n::1 localhost ip6-localhost ip6-loopback\n", 0o644)
}

func (id *identity) applyNetwork() error {
	if err := syscall.Sethostname([]byte(id.Hostname)); err != nil {
		return failf("", "hostname %s failed: %s", id.Hostname, strerror(errnoOf(err)))
	}
	return parallel(id.configureLink, id.writeNetFiles)
}

// parallel runs every step to its end and returns the first error in argument order.
func parallel(steps ...func() error) error {
	errs := make([]error, len(steps))
	done := make(chan struct{})
	for i, f := range steps {
		go func() {
			defer func() { done <- struct{}{} }()
			errs[i] = f()
		}()
	}
	for range steps {
		<-done
	}
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func writeAtomic(path, text string, mode os.FileMode) error {
	tmp := path + ".boat-tmp"
	if err := os.WriteFile(tmp, []byte(text), mode); err != nil {
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		return err
	}
	return os.Rename(tmp, path) // replaces a symlink, not its target
}

// opSetIdentity makes this VM somebody else. The link, the files, the machine id and each
// host key do not depend on each other and run side by side.
func opSetIdentity(req request, send sendFunc) error {
	id, err := parseIdentity(req)
	if err != nil {
		return err
	}
	restart, err := wantsSSHRestart(req)
	if err != nil {
		return err
	}
	if err := takeReseed(req["generation"]); err != nil {
		return err
	}
	var network, secrets time.Duration
	t0 := time.Now()
	err = parallel(
		func() error { defer func() { network = time.Since(t0) }(); return id.applyNetwork() },
		func() error { defer func() { secrets = time.Since(t0) }(); return parallel(newMachineID, newHostKeys) },
	)
	if err != nil {
		return err
	}
	if restart {
		t1 := time.Now()
		restartSSH()
		secrets += time.Since(t1)
	}
	if err := os.MkdirAll(boatDir, 0o777); err != nil {
		return err
	}
	text, err := json.Marshal(id)
	if err == nil {
		err = writeAtomic(filepath.Join(boatDir, "identity.json"), string(text), 0o600)
	}
	if err != nil {
		return err
	}
	ms := func(d time.Duration) int { return int(math.Round(d.Seconds() * 1000)) }
	return send(object{"ok": true, "ms": object{"network": ms(network), "secrets": ms(secrets)}})
}

// restoreIdentity re-applies the last set_identity at boot (it overrides the cmdline ip=).
func restoreIdentity() {
	b, err := os.ReadFile(filepath.Join(boatDir, "identity.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var id identity
	if err == nil {
		err = json.Unmarshal(b, &id)
	}
	if err == nil {
		err = id.applyNetwork()
	}
	if err != nil {
		logf("restore identity: %v", err)
	}
}
