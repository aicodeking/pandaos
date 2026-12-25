package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

// spec is who, where and with what a command runs. exec and cmd_start share it.
type spec struct {
	argv []string
	env  map[string]string
	cwd  string  // "" keeps the agent's
	user *passwd // nil keeps the agent's
	gids []uint32
}

// errChdir tells a missing working directory from a missing command.
type errChdir struct{ error }

func (e errChdir) Unwrap() error { return e.error }

type forkReq struct {
	sp    *spec
	files []uintptr // the child's stdin, stdout, stderr
	reply chan forkRes
}

type forkRes struct {
	pid int
	err error
}

var forks = make(chan forkReq)

func init() { go forkLoop() }

// forkLoop starts every child from one OS thread with a working directory of its own.
// The directory is entered as root, before the child drops to its user, and a failure to
// enter it is told apart from a failed exec; syscall.ProcAttr.Dir does neither.
func forkLoop() {
	runtime.LockOSThread()
	home, err := os.Getwd()
	if err != nil {
		home = "/"
	}
	if err := syscall.Unshare(syscall.CLONE_FS); err != nil {
		logf("unshare: %v", err)
		os.Exit(1) // chdir below would move the whole agent
	}
	for r := range forks {
		pid, err := forkIn(r.sp, r.files)
		if e := syscall.Chdir(home); e != nil { // do not keep the tenant's directory busy
			logf("chdir %s: %v", home, e)
		}
		r.reply <- forkRes{pid, err}
	}
}

func forkIn(sp *spec, files []uintptr) (int, error) {
	if sp.cwd != "" {
		if err := syscall.Chdir(sp.cwd); err != nil {
			return 0, errChdir{&fs.PathError{Op: "chdir", Path: sp.cwd, Err: err}}
		}
	}
	attr := &syscall.ProcAttr{Files: files, Sys: &syscall.SysProcAttr{Setsid: true}}
	for k, v := range sp.env {
		attr.Env = append(attr.Env, k+"="+v)
	}
	if sp.user != nil {
		attr.Sys.Credential = &syscall.Credential{Uid: sp.user.uid, Gid: sp.user.gid, Groups: sp.gids}
	}
	failed := syscall.ENOENT
	for _, exe := range candidates(sp) {
		pid, err := syscall.ForkExec(exe, sp.argv, attr)
		if err == nil {
			return pid, nil
		}
		if e := errnoOf(err); e != syscall.ENOENT && e != syscall.ENOTDIR && failed == syscall.ENOENT {
			failed = e // like execvp: the first other error wins, and the search goes on
		}
	}
	return 0, &fs.PathError{Op: "exec", Path: sp.argv[0], Err: failed}
}

// candidates are the files argv[0] may mean on the child's own PATH. It runs on the
// forking thread: relative PATH entries are relative to the child's directory.
func candidates(sp *spec) []string {
	if strings.Contains(sp.argv[0], "/") {
		return []string{sp.argv[0]}
	}
	path, ok := sp.env["PATH"]
	if !ok {
		path = "/bin:/usr/bin"
	}
	var out []string
	for _, dir := range strings.Split(path, ":") {
		exe := sp.argv[0]
		if dir != "" {
			exe = strings.TrimSuffix(dir, "/") + "/" + exe
		}
		if err := syscall.Access(exe, 0); err != syscall.ENOENT && err != syscall.ENOTDIR {
			out = append(out, exe)
		}
	}
	return out
}

func forkExec(sp *spec, files []uintptr) (int, error) {
	hasNUL := func(s string) bool { return strings.Contains(s, "\x00") }
	if slices.ContainsFunc(sp.argv, hasNUL) {
		return 0, &opError{"embedded null byte", codeInvalid}
	}
	for _, v := range sp.env {
		if hasNUL(v) {
			return 0, &opError{"embedded null byte", codeInvalid}
		}
	}
	r := forkReq{sp, files, make(chan forkRes, 1)}
	forks <- r
	res := <-r.reply
	return res.pid, res.err
}

// spawnError is the reply for a command that did not start.
func spawnError(err error, sp *spec) *opError {
	var oe *opError
	if errors.As(err, &oe) {
		return oe
	}
	text, e := pyOSError(err), errnoOf(err)
	if e == syscall.EACCES || e == syscall.EPERM {
		return &opError{text, codeDenied}
	}
	if e == syscall.ENOENT {
		_, isDir := err.(errChdir)
		if _, serr := os.Stat(sp.cwd); sp.cwd != "" && (isDir || serr != nil) {
			return &opError{"cwd " + sp.cwd + ": " + strerror(e), codeSpawn}
		}
	}
	return &opError{text, codeSpawn}
}

type stream struct {
	name string // stdout or stderr
	file *os.File
}

// child is a started command and the agent's ends of its pipes or terminal.
type child struct {
	pid    int
	tty    bool
	stdin  *os.File
	outs   []stream
	exited chan struct{} // closed once status is set
	status syscall.WaitStatus
}

func (c *child) reap() {
	for {
		if _, err := syscall.Wait4(c.pid, &c.status, 0, nil); err != syscall.EINTR {
			break
		}
	}
	close(c.exited)
}

func (c *child) hasExited() bool {
	select {
	case <-c.exited:
		return true
	default:
		return false
	}
}

// signalGroup signals the command's whole process group, which may outlive its leader.
func (c *child) signalGroup(sig syscall.Signal) { syscall.Kill(-c.pid, sig) }

// pipe returns the agent's end, polled, and the child's, blocking.
func pipe(childReads bool) (ours *os.File, theirs int, err error) {
	var p [2]int
	if err = syscall.Pipe2(p[:], syscall.O_CLOEXEC); err != nil {
		return nil, -1, err
	}
	mine, theirs := p[0], p[1]
	if childReads {
		mine, theirs = p[1], p[0]
	}
	syscall.SetNonblock(mine, true)
	return os.NewFile(uintptr(mine), "pipe"), theirs, nil
}

func ioctl(fd int, req uintptr, arg unsafe.Pointer) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, uintptr(arg)); e != 0 {
		return e
	}
	return nil
}

func openPTY() (master, slave int, err error) {
	master, err = syscall.Open("/dev/ptmx", syscall.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return -1, -1, &fs.PathError{Op: "open", Path: "/dev/ptmx", Err: err}
	}
	var unlock, n int32
	if err = ioctl(master, syscall.TIOCSPTLCK, unsafe.Pointer(&unlock)); err == nil {
		err = ioctl(master, syscall.TIOCGPTN, unsafe.Pointer(&n))
	}
	if err == nil {
		slave, err = syscall.Open("/dev/pts/"+strconv.Itoa(int(n)), syscall.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	}
	if err != nil {
		syscall.Close(master)
	}
	return master, slave, err
}

func spawnTTY(sp *spec) (*child, error) {
	master, slave, err := openPTY()
	if err != nil {
		return nil, err
	}
	defer syscall.Close(slave)
	syscall.SetNonblock(master, true)
	c := &child{tty: true, exited: make(chan struct{})}
	c.outs = []stream{{"stdout", os.NewFile(uintptr(master), "ptmx")}}
	c.stdin = c.outs[0].file
	if c.pid, err = forkExec(sp, []uintptr{uintptr(slave), uintptr(slave), uintptr(slave)}); err != nil {
		c.outs[0].file.Close()
		return nil, err
	}
	go c.reap()
	return c, nil
}

func spawnPipes(sp *spec) (_ *child, err error) {
	c := &child{exited: make(chan struct{})}
	var theirs [3]int
	var ours [3]*os.File
	for i := range theirs {
		if ours[i], theirs[i], err = pipe(i == 0); err != nil {
			break
		}
		defer syscall.Close(theirs[i])
	}
	if err == nil {
		c.pid, err = forkExec(sp, []uintptr{uintptr(theirs[0]), uintptr(theirs[1]), uintptr(theirs[2])})
	}
	if err != nil {
		for _, f := range ours {
			f.Close() // nil-safe
		}
		return nil, err
	}
	c.stdin, c.outs = ours[0], []stream{{"stdout", ours[1]}, {"stderr", ours[2]}}
	go c.reap()
	return c, nil
}

func spawn(sp *spec, tty bool) (*child, error) {
	start := spawnPipes
	if tty {
		start = spawnTTY
	}
	c, err := start(sp)
	if err != nil {
		oe := spawnError(err, sp)
		return nil, &opError{"spawn: " + oe.msg, oe.code}
	}
	return c, nil
}

func isAbs(p string) bool { return strings.HasPrefix(p, "/") }

// resolveCwd resolves ~, ~/... and relative paths against home, never the agent's "/".
func resolveCwd(v any, home string) (string, error) {
	cwd, ok := v.(string)
	if !ok || strings.Contains(cwd, "\x00") {
		return "", &opError{"cwd must be a string without NUL", codeInvalid}
	}
	switch {
	case isAbs(cwd):
		return cwd, nil
	case home == "":
		return "", &opError{"cwd " + cwd + ": target user has no home directory", codeSpawn}
	case cwd == "~":
		return home, nil
	}
	return filepath.Join(home, strings.TrimPrefix(cwd, "~/")), nil
}
