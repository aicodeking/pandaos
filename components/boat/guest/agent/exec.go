package main

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	killGrace        = 2 * time.Second // SIGTERM -> SIGKILL on timeout
	killRepeat       = 100 * time.Millisecond
	drainGrace       = time.Second // keep reading after exit (children holding pipes)
	defaultTimeout   = 600.0       // seconds
	readMin, readMax = 4 << 10, 64 << 10
)

// trustedRootExec: boatd's own commands get a fixed environment, because the tenant's
// could steer the dynamic loader before the program's first line runs.
func trustedRootExec(req request, pw *passwd) (bool, error) {
	v, ok := req["trusted_root_exec"]
	if !ok {
		return false, nil
	}
	if v != true || req["user"] != "root" || os.Geteuid() != 0 || pw == nil || pw.uid != 0 || pw.gid != 0 {
		return false, &opError{"trusted_root_exec requires explicit root and literal true", codeInvalid}
	}
	env, hasEnv := req["env"]
	m, isMap := env.(map[string]any)
	tty, hasTTY := req["tty"]
	if hasEnv && (!isMap || len(m) > 0) || hasTTY && tty != false || req["cwd"] != nil {
		return false, &opError{"trusted_root_exec forbids env, tty and cwd overrides", codeInvalid}
	}
	return true, nil
}

func trustedEnv() map[string]string {
	return map[string]string{"PATH": "/usr/sbin:/usr/bin:/sbin:/bin", "HOME": "/root",
		"USER": "root", "LOGNAME": "root", "LANG": "C", "SHELL": "/bin/sh"}
}

func execEnv(req request, pw *passwd) (map[string]string, error) {
	env := map[string]string{"PATH": "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"LANG": "C.UTF-8", "TERM": "dumb"}
	if truthy(req["tty"]) {
		env["TERM"] = "xterm-256color"
	}
	if pw != nil {
		env["HOME"], env["USER"], env["LOGNAME"], env["SHELL"] = pw.home, pw.name, pw.name, pw.shell
		env["PATH"] = pw.home + "/.local/bin:" + pw.home + "/.cargo/bin:" + pw.home + "/.bun/bin:" + env["PATH"]
	} else {
		env["HOME"] = envOr("HOME", "/")
	}
	managed, err := readEnvFile(false)
	if err != nil {
		return nil, err
	}
	for k, v := range managed {
		env[k] = v
	}
	if !truthy(req["env"]) {
		return env, nil
	}
	extra, ok := req["env"].(map[string]any)
	if !ok {
		return nil, &opError{"env must be an object", codeInvalid}
	}
	for k, v := range extra {
		if !validEnvKey(k) {
			return nil, &opError{"bad env key: " + pyRepr(k), codeInvalid}
		}
		env[k] = pyStr(v)
	}
	return env, nil
}

func argvOf(req request) ([]string, error) {
	list, _ := req["argv"].([]any)
	argv := make([]string, len(list))
	ok := len(list) > 0
	for i, a := range list {
		var isStr bool
		argv[i], isStr = a.(string)
		ok = ok && isStr
	}
	if !ok {
		return nil, &opError{"argv must be a non-empty list of strings", codeInvalid}
	}
	return argv, nil
}

func ownHome() string {
	if h := os.Getenv("HOME"); h != "" {
		return h
	}
	uid := uint32(os.Getuid())
	if p, _ := findUser(func(p *passwd) bool { return p.uid == uid }); p != nil {
		return p.home
	}
	return ""
}

func runSpec(req request) (*spec, error) {
	argv, err := argvOf(req)
	if err != nil {
		return nil, err
	}
	name, ok := req["user"]
	if !ok {
		name = execUser
	}
	pw, err := userInfo(name)
	if err != nil {
		return nil, err
	}
	trusted, err := trustedRootExec(req, pw)
	if err != nil {
		return nil, err
	}
	if trusted {
		return &spec{argv: argv, env: trustedEnv(), cwd: "/root", user: pw}, nil // no extra groups
	}
	sp := &spec{argv: argv, user: pw}
	home := ""
	if pw != nil {
		home = pw.home
		sp.cwd = home
	}
	if cwd := req["cwd"]; cwd != nil && cwd != "" {
		if pw == nil {
			home = ownHome()
		}
		if sp.cwd, err = resolveCwd(cwd, home); err != nil {
			return nil, err
		}
	}
	if sp.env, err = execEnv(req, pw); err != nil {
		return nil, err
	}
	if pw != nil {
		sp.gids, err = pw.groups()
	}
	return sp, err
}

type streamLine struct {
	Stream string `json:"stream"`
	Data   []byte `json:"data_b64"`
}

// relay passes a child's output on until it is closed; from then on the output is read
// and dropped. Closing the pipes at once would kill a backgrounded child (`server &`)
// with SIGPIPE on its next log line, after exec has already reported success.
type relay struct {
	mu     sync.Mutex
	emit   sendFunc // nil once closed
	failed chan error
}

func (r *relay) close() {
	r.mu.Lock()
	r.emit = nil
	r.mu.Unlock()
}

func (r *relay) pass(name string, data []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.emit == nil {
		return
	}
	if err := r.emit(streamLine{name, data}); err != nil {
		r.emit = nil
		r.failed <- err // buffered; sent at most once
	}
}

func (r *relay) copy(s stream, eof chan<- struct{}) {
	buf := make([]byte, readMin)
	for {
		n, err := s.file.Read(buf)
		if n > 0 {
			r.pass(s.name, buf[:n])
		}
		if err != nil { // EOF, or EIO on a pty once the child side is gone
			break
		}
		if n == len(buf) && n < readMax {
			buf = make([]byte, readMax)
		}
	}
	s.file.Close()
	eof <- struct{}{}
}

// pump streams output until EOF, or a short drain after the exit. An error means the
// reply cannot be written any more; the command then runs on, unwatched.
func (c *child) pump(emit sendFunc, deadline time.Time) (timedOut bool, err error) {
	r := &relay{emit: emit, failed: make(chan error, 1)}
	defer r.close()
	eof := make(chan struct{}, len(c.outs))
	for _, s := range c.outs {
		go r.copy(s, eof)
	}
	limit := time.NewTimer(time.Until(deadline))
	defer limit.Stop()
	var kill, drain <-chan time.Time
	exited := c.exited
	for open := len(c.outs); open > 0; {
		select {
		case <-eof:
			open--
		case err := <-r.failed:
			return timedOut, err
		case <-limit.C:
			timedOut = true
			c.signalGroup(syscall.SIGTERM)
			kill = time.After(killGrace)
		case <-kill:
			c.signalGroup(syscall.SIGKILL)
			kill = time.After(killRepeat)
		case <-exited:
			exited, drain = nil, time.After(drainGrace)
		case <-drain: // background children keep their pipes
			return timedOut, nil
		}
	}
	select {
	case <-c.exited:
	case <-time.After(max(0, time.Until(deadline)) + killGrace):
		timedOut = true
		c.signalGroup(syscall.SIGKILL)
	}
	return timedOut, nil
}

// exitReply is the exec's last line. After a timeout the kill is already sent: a process
// in uninterruptible sleep (stuck on I/O) does not die from it, and an unbounded wait
// would leave the host without an answer.
func (c *child) exitReply(timedOut bool) object {
	if timedOut {
		select {
		case <-c.exited:
		case <-time.After(killGrace):
			return object{"exit": 137, "signal": "SIGKILL", "timed_out": true, "error": fmt.Sprintf(
				"pid %d did not exit after SIGKILL (uninterruptible sleep, likely stuck on I/O)", c.pid)}
		}
	}
	<-c.exited
	res := object{"exit": c.status.ExitStatus()}
	if c.status.Signaled() {
		res["exit"], res["signal"] = 128+int(c.status.Signal()), signalName(c.status.Signal())
	}
	if timedOut {
		res["timed_out"] = true
	}
	return res
}

func (c *child) feedStdin(data []byte) {
	if c.tty {
		if len(data) > 0 {
			c.stdin.Write(append(data, 4)) // ^D = EOF on a cooked pty
		}
		return // the master stays open for the output
	}
	c.stdin.Write(data) // EPIPE: the command does not read it
	c.stdin.Close()
}

func (c *child) run(emit sendFunc, stdin []byte, timeout float64) error {
	touch(+1)
	go c.feedStdin(stdin)
	timedOut, err := c.pump(emit, time.Now().Add(seconds(timeout)))
	if c.tty {
		c.outs[0].file.Close()
	}
	touch(-1)
	if err != nil {
		return err
	}
	return emit(c.exitReply(timedOut))
}

func execTimeout(req request) (float64, error) {
	if !truthy(req["timeout_s"]) {
		return defaultTimeout, nil
	}
	return pyFloat(req["timeout_s"])
}

func startExec(req request) (*child, error) {
	sp, err := runSpec(req)
	if err != nil {
		return nil, err
	}
	return spawn(sp, truthy(req["tty"]))
}

func opExec(req request, send sendFunc) error {
	timeout, err := execTimeout(req)
	if err != nil {
		return err
	}
	if req["session"] != nil {
		return execSession(req, send, timeout)
	}
	stdin, err := b64d(req["stdin_b64"])
	if err != nil {
		return err
	}
	c, err := startExec(req)
	if err != nil {
		return err
	}
	return c.run(send, stdin, timeout)
}

// runCmd runs one of the image's own tools as the agent itself.
func runCmd(stdin string, argv ...string) (code int, stdout, stderr string, err error) {
	env := map[string]string{}
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		env[k] = v
	}
	c, err := spawn(&spec{argv: argv, env: env}, false)
	if err != nil {
		return 0, "", "", err
	}
	go c.feedStdin([]byte(stdin))
	var out, errOut strings.Builder
	timedOut, _ := c.pump(func(v any) error {
		if l := v.(streamLine); l.Stream == "stdout" {
			out.Write(l.Data)
		} else {
			errOut.Write(l.Data)
		}
		return nil
	}, time.Now().Add(time.Minute))
	if timedOut {
		return 0, "", "", &opError{strings.Join(argv, " ") + " timed out after 60 seconds", ""}
	}
	<-c.exited
	code = c.status.ExitStatus() // -1 after a signal
	return code, out.String(), errOut.String(), nil
}

// mustRun is runCmd for a tool that has to succeed.
func mustRun(argv ...string) error {
	code, stdout, stderr, err := runCmd("", argv...)
	if err != nil || code == 0 {
		return err
	}
	if stderr == "" {
		stderr = stdout
	}
	return &opError{strings.Join(argv, " ") + " failed: " + strings.TrimSpace(stderr), ""}
}

func succeeds(argv ...string) bool {
	code, _, _, err := runCmd("", argv...)
	return err == nil && code == 0
}
