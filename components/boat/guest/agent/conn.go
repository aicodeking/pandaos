package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"runtime/debug"
	"sync"
	"unicode/utf8"
)

const maxLine = 64 << 20 // one request line (base64 chunks included)

type (
	request map[string]any
	object  = map[string]any
	// sendFunc writes one reply line. Its error is always an errConn.
	sendFunc func(any) error
	opFunc   func(request, sendFunc) error
)

// opError is an error reply; code may be empty.
type opError struct{ msg, code string }

func (e *opError) Error() string { return e.msg }

// errConn: the reply could not be written, so the connection is over.
type errConn struct{ error }

// ops need only the root disk, /run and the network device when early; every other op
// waits for bootedFile. Before that /tmp is still to be emptied by systemd-tmpfiles,
// docker.sock does not exist and the disk has its image size.
var ops map[string]struct {
	run   opFunc
	early bool
}

func init() {
	ops = map[string]struct {
		run   opFunc
		early bool
	}{
		"health":       {opHealth, true},
		"reseed":       {opReseed, true},
		"set_identity": {opSetIdentity, true},
		"set_clock":    {opSetClock, true},
		"set_env":      {opSetEnv, true},
		"get_env":      {opGetEnv, true},
		"sync":         {opSync, true},
		"shutdown":     {opShutdown, true},
		"exec":         {opExec, false},
		"exec_attach":  {opExecAttach, false},
	}
}

func encodeLine(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(v) // ends in \n
	return b.Bytes(), err
}

// readLine returns the next line with its newline. A last line without one is returned
// too; a line past maxLine is cut one byte over it.
func readLine(r *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		chunk, err := r.ReadSlice('\n')
		if len(line)+len(chunk) > maxLine {
			return append(line, chunk...)[:maxLine+1], nil
		}
		if err == nil && line == nil {
			return chunk, nil // valid until the next read; the caller parses it first
		}
		line = append(line, chunk...)
		if err == nil || (len(line) > 0 && err == io.EOF) {
			return line, nil
		}
		if err != bufio.ErrBufferFull {
			return nil, err
		}
	}
}

func parseRequest(line []byte) (request, error) {
	if !utf8.Valid(line) {
		return nil, &opError{"request is not valid UTF-8", codeInvalid}
	}
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.UseNumber() // unix_ns does not fit a float64
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, &opError{"bad JSON: " + err.Error(), codeInvalid}
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, &opError{"bad JSON: extra data", codeInvalid}
	}
	req, ok := v.(map[string]any)
	if !ok {
		return nil, &opError{"request must be an object", codeInvalid}
	}
	return req, nil
}

func dispatch(line []byte, send sendFunc) error {
	req, err := parseRequest(line)
	if err != nil {
		return err
	}
	name, _ := req["op"].(string)
	op, ok := ops[name]
	if !ok {
		return &opError{"unknown op: " + pyRepr(req["op"]), codeInvalid}
	}
	if !op.early {
		if err := waitBooted(); err != nil {
			return err
		}
	}
	return op.run(req, send)
}

func errorReply(err error) object {
	msg, code := err.Error(), osErrorCode(err)
	var oe *opError
	if errors.As(err, &oe) {
		msg, code = oe.msg, oe.code
	} else if cls := osErrorClass(err); cls != "" {
		msg = cls + ": " + pyOSError(err)
	}
	if code == "" {
		return object{"error": msg}
	}
	return object{"error": msg, "code": code}
}

func handleConn(c io.ReadWriteCloser) {
	defer c.Close()
	defer func() { // a bug in one op ends its connection, not every running exec
		if p := recover(); p != nil {
			logf("panic: %v\n%s", p, debug.Stack())
		}
	}()
	var mu sync.Mutex
	send := func(v any) error {
		b, ok := v.([]byte)
		if !ok {
			var err error
			if b, err = encodeLine(v); err != nil {
				return err
			}
		}
		mu.Lock()
		defer mu.Unlock()
		if _, err := c.Write(b); err != nil {
			return errConn{err}
		}
		return nil
	}
	r := bufio.NewReaderSize(c, 32<<10)
	for {
		line, err := readLine(r)
		if err != nil {
			return
		}
		if len(line) > maxLine {
			send(object{"error": "request too large", "code": codeInvalid})
			return
		}
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		if err = dispatch(line, send); err == nil {
			continue
		}
		var gone errConn
		if errors.As(err, &gone) || send(errorReply(err)) != nil {
			return
		}
	}
}
