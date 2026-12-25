// boat guest agent: JSON lines over AF_VSOCK port 1024 (stdlib only, no cgo).
//
// Each request is one JSON object per line; a connection carries many requests in
// sequence. Replies are JSON lines, errors are {"error": "...", "code": "..."}.
// See ../README.md for the op reference. Compiled, so that a restored VM pages in one
// small binary and not an interpreter with its modules.
package main

import (
	"fmt"
	"net"
	"os"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	version   = "1"
	vsockPort = 1024
	afVsock   = 40
	// boat-booted.service makes it once basic.target is reached and the root disk is grown.
	bootPoll = 2 * time.Millisecond
)

// Variables only so that tests can point them elsewhere.
var (
	runtimeDir    = "/run/boat"
	bootedTimeout = 60 * time.Second
	bootedFile    = "/run/boat/booted"
	boatDir       = envOr("BOAT_DIR", "/etc/boat")
	execUser      = envOr("BOAT_EXEC_USER", "dev")
	iface         = envOr("BOAT_IFACE", "eth0")
	started       = time.Now()
	booted        atomic.Bool // main clears it in a guest
)

func envOr(key, def string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return def
}

func logf(format string, a ...any) { fmt.Fprintf(os.Stderr, "boat-agent: "+format+"\n", a...) }

// waitBooted returns once the guest is up, and refuses the op if that takes longer than
// the timeout. The next request looks again.
func waitBooted() error {
	deadline := time.Now().Add(bootedTimeout)
	for !booted.Load() {
		if _, err := os.Stat(bootedFile); err == nil {
			booted.Store(true)
		} else if time.Now().After(deadline) {
			return &opError{"the guest is still booting (boat-booted.service has not run)", ""}
		} else {
			time.Sleep(bootPoll)
		}
	}
	return nil
}

// listenVsock binds port 1024 on every CID. The net package has no AF_VSOCK.
func listenVsock() (*os.File, error) {
	fd, err := syscall.Socket(afVsock, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC|syscall.SOCK_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	sa := struct { // struct sockaddr_vm
		family, reserved uint16
		port, cid        uint32
		flags            uint8
		zero             [3]uint8
	}{family: afVsock, port: vsockPort, cid: ^uint32(0)}
	if _, _, e := syscall.Syscall(syscall.SYS_BIND, uintptr(fd), uintptr(unsafe.Pointer(&sa)), unsafe.Sizeof(sa)); e != 0 {
		return nil, e
	}
	if err := syscall.Listen(fd, 64); err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), "vsock"), nil
}

func acceptVsock(l *os.File) (*os.File, error) {
	raw, err := l.SyscallConn()
	if err != nil {
		return nil, err
	}
	var fd uintptr
	var e syscall.Errno
	err = raw.Read(func(s uintptr) bool {
		fd, _, e = syscall.Syscall6(syscall.SYS_ACCEPT4, s, 0, 0, syscall.SOCK_CLOEXEC|syscall.SOCK_NONBLOCK, 0, 0)
		return e != syscall.EAGAIN
	})
	if err != nil {
		return nil, err
	}
	if e != 0 {
		return nil, e
	}
	return os.NewFile(fd, "vsock-conn"), nil
}

func serveVsock() error {
	l, err := listenVsock()
	if err != nil {
		return err
	}
	logf("listening on vsock:%d", vsockPort)
	for {
		c, err := acceptVsock(l)
		if err == syscall.EINTR || err == syscall.ECONNABORTED {
			continue
		}
		if err != nil {
			return err
		}
		go handleConn(c)
	}
}

func serveTCP(addr string) error { // tests
	l, err := net.Listen("tcp4", addr)
	if err != nil {
		return err
	}
	logf("listening on %s", l.Addr())
	for {
		c, err := l.Accept()
		if err != nil {
			return err
		}
		go handleConn(c)
	}
}

func main() {
	var err error
	if len(os.Args) == 3 && os.Args[1] == "--tcp" {
		booted.Store(true)
		err = serveTCP(os.Args[2])
	} else {
		// boat-managed-env.service makes it, last, once /run is known to be the boot's tmpfs.
		// If it fails, nothing is served.
		for {
			if st, e := os.Stat(runtimeDir); e == nil && st.IsDir() {
				break
			}
			time.Sleep(bootPoll)
		}
		restoreIdentity()
		err = serveVsock()
	}
	logf("%v", err)
	os.Exit(1)
}
