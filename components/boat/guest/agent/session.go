package main

import (
	"sync"
	"time"
)

// Firecracker resets the vsock transport on every snapshot, so a fork (or a snapshot) of
// a running VM drops each connection in the guest; the host never hears of it. An exec
// with a "session" id keeps its reply lines, and exec_attach replays them from where the
// host got to and takes the stream over.
const (
	sessionLogMax = 16 << 20 // bytes of reply lines kept for a reattach
	sessionLinger = 300 * time.Second
	streamSpaces  = 3 // the log is sized as the Python agent did: with ", " and ": "
)

type target struct{ send sendFunc }

type session struct {
	mu     sync.Mutex
	cond   *sync.Cond
	to     *target  // where lines go; nil once a send failed
	lines  [][]byte // encoded replies, the oldest dropped past sessionLogMax
	base   int64    // index of lines[0]
	size   int
	done   bool
	doneAt time.Time
}

var (
	sessionsMu sync.Mutex
	sessions   = map[string]*session{}
)

// emit never fails: a session outlives its connection.
func (s *session) emit(v any) error {
	line, err := encodeLine(v)
	if err != nil {
		return err
	}
	_, isStream := v.(streamLine)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lines = append(s.lines, line)
	s.size += len(line) - 1 + streamSpaces
	for s.size > sessionLogMax && len(s.lines) > 1 {
		s.size -= len(s.lines[0]) - 1 + streamSpaces
		s.lines[0] = nil
		s.lines = s.lines[1:]
		s.base++
	}
	if s.to != nil && s.to.send(line) != nil {
		s.to = nil // the connection is gone (vsock reset): park until a reattach
	}
	if !isStream { // the final line
		s.done, s.doneAt = true, time.Now()
	}
	s.cond.Broadcast()
	return nil
}

// attach replays the lines from seen on, then streams until the end or another attach.
func (s *session) attach(seen int64, send sendFunc) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	end := s.base + int64(len(s.lines))
	if seen < s.base || seen > end {
		return failf("", "exec session output lost: have lines %d-%d, asked from %d", s.base, end, seen)
	}
	me := &target{send}
	s.to = me
	for _, line := range s.lines[seen-s.base:] {
		if err := send(line); err != nil {
			return err // this attach ends; the session stays parked
		}
	}
	for s.to == me && !s.done {
		s.cond.Wait()
	}
	return nil
}

func sessionID(v any) (string, error) {
	id, ok := v.(string)
	if !ok || !isToken(id, 1, 64) {
		return "", &opError{"bad session id", codeInvalid}
	}
	return id, nil
}

func getSession(id string) *session {
	sessionsMu.Lock()
	defer sessionsMu.Unlock()
	return sessions[id]
}

// newSession registers id, or returns nil if it exists: ids are single use.
func newSession(id string, send sendFunc) *session {
	sessionsMu.Lock()
	defer sessionsMu.Unlock()
	for k, s := range sessions {
		s.mu.Lock()
		old := s.done && time.Since(s.doneAt) > sessionLinger
		s.mu.Unlock()
		if old {
			delete(sessions, k)
		}
	}
	if sessions[id] != nil {
		return nil
	}
	s := &session{to: &target{send}}
	s.cond = sync.NewCond(&s.mu)
	sessions[id] = s
	return s
}

func execSession(req request, send sendFunc, timeout float64) error {
	id, err := sessionID(req["session"])
	if err != nil {
		return err
	}
	// Registered before the spawn: a host that finds no session after a reset knows the
	// exec never started and may send it again.
	s := newSession(id, send)
	if s == nil {
		return failf(codeExists, "session exists: %s", id)
	}
	return s.run(req, timeout)
}

func (s *session) run(req request, timeout float64) error {
	defer func() { // never leave an attach waiting on a dead exec
		s.mu.Lock()
		done := s.done
		s.mu.Unlock()
		if !done {
			s.emit(object{"exit": 255, "error": "exec failed in the agent"})
		}
	}()
	stdin, err := b64d(req["stdin_b64"])
	if err != nil {
		return err
	}
	c, err := startExec(req)
	if err != nil {
		return s.emit(errorReply(err))
	}
	return c.run(s.emit, stdin, timeout)
}

// opExecAttach takes over exec session req.session from line req.seen, after an
// {"attached": id} line. With seen 0 and req.exec, a session the agent never got (the exec
// request was lost in the reset) is started here instead; ids are single use, so it runs
// once.
func opExecAttach(req request, send sendFunc) error {
	id, err := sessionID(req["session"])
	if err != nil {
		return err
	}
	seen := int64(0)
	if v, ok := req["seen"]; ok {
		if seen, ok = strictInt(v); !ok || seen < 0 {
			return &opError{"seen must be a non-negative integer", codeInvalid}
		}
	}
	s := getSession(id)
	exec, canStart := req["exec"].(map[string]any)
	switch {
	case s != nil:
		err = send(object{"attached": id})
	case seen == 0 && canStart:
		if err = send(object{"attached": id, "started": true}); err != nil {
			return err
		}
		timeout, terr := execTimeout(exec)
		if terr != nil {
			return terr
		}
		if s = newSession(id, send); s != nil {
			return s.run(exec, timeout)
		}
		s = getSession(id) // another connection started it meanwhile
	}
	if err != nil {
		return err
	}
	if s == nil {
		return &opError{"no such exec session", codeNotFound}
	}
	return s.attach(seen, send)
}
