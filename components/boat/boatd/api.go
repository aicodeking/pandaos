package main

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Internal API on /run/boat/boatd.sock. Success bodies are the object itself;
// errors are {"error": "..."} with a 4xx/5xx status. See ../PROTOCOL.md.

const fileChunk = 1 << 20

var reMode = regexp.MustCompile(`^[0-7]{3,4}$`)

func (m *Manager) routes() *http.ServeMux {
	mux := http.NewServeMux()
	h := func(pattern string, f func(*http.Request) (any, error)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			v, err := f(r)
			if err != nil {
				writeErr(w, err)
				return
			}
			code := http.StatusOK
			if r.Method == "POST" && (strings.HasSuffix(pattern, "/v1/vms") || strings.HasSuffix(pattern, "/fork") ||
				strings.HasSuffix(pattern, "snapshots") || strings.HasSuffix(pattern, "/prepare") || strings.HasSuffix(pattern, "/import") || strings.HasSuffix(pattern, "/ports")) {
				code = http.StatusCreated
			}
			writeJSON(w, code, v)
		})
	}
	h("GET /v1/health", func(*http.Request) (any, error) {
		return map[string]any{"ok": true, "conntrack_flush_errors": m.ctFlushErrs.Load()}, nil
	})
	h("POST /v1/vms", func(r *http.Request) (any, error) {
		var req CreateReq
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		if req.Count != 0 && req.Count != 1 {
			vms, err := m.CreateBatch(r.Context(), req)
			if err != nil {
				return nil, err
			}
			return map[string]any{"vms": vms}, nil
		}
		return m.Create(r.Context(), req)
	})
	h("GET /v1/vms", func(r *http.Request) (any, error) {
		q := r.URL.Query()
		if q.Get("view") == "ssh" {
			return map[string]any{"vms": m.listSSHSummary(q.Get("team"), q.Get("include_pending") == "true")}, nil
		}
		vms := withoutSpares(m.list(q.Get("team")))
		if q.Get("include_pending") != "true" {
			visible := vms[:0]
			for _, v := range vms {
				if !v.PendingCopy {
					visible = append(visible, v)
				}
			}
			vms = visible
		}
		return map[string]any{"vms": vms}, nil
	})
	h("GET /v1/vms/ssh-summary", func(r *http.Request) (any, error) {
		q := r.URL.Query()
		return map[string]any{"vms": m.listSSHSummary(q.Get("team"), q.Get("include_pending") == "true")}, nil
	})
	h("GET /v1/vms/{id}", func(r *http.Request) (any, error) {
		q := r.URL.Query()
		if q.Get("view") == "ssh" {
			return m.getSSHSummary(r.PathValue("id"), q.Get("include_pending") == "true")
		}
		v, err := m.get(r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		if v.Spare || v.PendingCopy && q.Get("include_pending") != "true" {
			return nil, errNotFound
		}
		return v, nil
	})
	h("PATCH /v1/vms/{id}", func(r *http.Request) (any, error) {
		var b PatchReq
		if err := decode(r, &b); err != nil {
			return nil, err
		}
		return m.Patch(r.PathValue("id"), b)
	})
	del := func(r *http.Request) (any, error) { return m.Delete(r.Context(), r.PathValue("id")) }
	h("DELETE /v1/vms/{id}", del)
	h("POST /v1/vms/{id}/delete", del)
	h("POST /v1/vms/{id}/stop", func(r *http.Request) (any, error) {
		var b struct {
			Force bool `json:"force"`
		}
		if err := decode(r, &b); err != nil {
			return nil, err
		}
		if b.Force {
			return m.stop(r.Context(), r.PathValue("id"), "force", true)
		}
		return m.Stop(r.Context(), r.PathValue("id"), "api")
	})
	h("POST /v1/vms/{id}/start", func(r *http.Request) (any, error) {
		var b StartReq
		if err := decode(r, &b); err != nil {
			return nil, err
		}
		v, err := m.startVM(r.Context(), r.PathValue("id"), b.Env, b.TTLS, b.FreshBoot)
		if b.FailFast {
			err = failFast(err) // admission never waits in boatd; only the label differs
		}
		return v, err
	})
	fork := func(r *http.Request) (any, error) {
		var b ForkReq
		if err := decode(r, &b); err != nil {
			return nil, err
		}
		pending := strings.HasSuffix(r.URL.Path, "/prepare")
		v, err := m.forkOpts(r.Context(), r.PathValue("id"), b.Name, b.Team, b.Labels, b.TTLS, pending, pending && b.ReprovisionSSH)
		if pending && err == nil && r.Context().Err() != nil { // nobody learns its id, so nobody releases it
			_, err = m.Delete(context.WithoutCancel(r.Context()), v.ID)
			err = errors.Join(r.Context().Err(), err)
		}
		if b.FailFast {
			err = failFast(err)
		}
		return v, err
	}
	h("POST /v1/vms/{id}/fork", fork)
	h("POST /v1/vms/{id}/fork/prepare", fork)
	h("POST /v1/vms/{id}/release", func(r *http.Request) (any, error) {
		var b struct {
			Env       map[string]string `json:"env"`
			FreshBoot bool              `json:"fresh_boot"`
		}
		if err := decode(r, &b); err != nil {
			return nil, err
		}
		return m.releaseCopy(r.Context(), r.PathValue("id"), b.Env, b.FreshBoot)
	})
	h("GET /v1/vms/{id}/env", func(r *http.Request) (any, error) {
		return m.agentPass(r, map[string]string{"op": "get_env"})
	})
	h("POST /v1/vms/{id}/env", func(r *http.Request) (any, error) {
		var b struct {
			Vars map[string]string `json:"vars"`
		}
		if err := decode(r, &b); err != nil {
			return nil, err
		}
		if err := validEnv(b.Vars); err != nil {
			return nil, err
		}
		return m.agentPass(r, map[string]any{"op": "set_env", "vars": b.Vars})
	})
	h("POST /v1/vms/{id}/ssh-policy", func(r *http.Request) (any, error) {
		var req sshPolicyRequest
		if err := decode(r, &req); err != nil {
			return nil, err
		}
		return m.installSSHPolicy(r.Context(), r.PathValue("id"), req)
	})
	h("POST /v1/vms/ssh-policy-batch", func(r *http.Request) (any, error) {
		var req sshPolicyBatchRequest
		if err := decodeLimit(r, &req, 48<<20); err != nil {
			return nil, err
		}
		return m.installSSHPolicyBatch(r.Context(), req)
	})
	h("POST /v1/vms/{id}/agent", m.agentHandler)
	h("POST /v1/vms/{id}/resize", func(r *http.Request) (any, error) {
		var b ResizeReq
		if err := decode(r, &b); err != nil {
			return nil, err
		}
		return m.Resize(r.Context(), r.PathValue("id"), b)
	})
	h("POST /v1/vms/{id}/desktop", func(r *http.Request) (any, error) {
		var b struct{ Action, Token string }
		if err := decode(r, &b); err != nil {
			return nil, err
		}
		req := map[string]any{"op": "desktop", "action": b.Action}
		if b.Token != "" {
			req["token"] = b.Token
		}
		return m.agentPass(r, req)
	})
	h("POST /v1/vms/{id}/ports", func(r *http.Request) (any, error) {
		var b struct {
			Port      int  `json:"port"`
			GuestPort int  `json:"guest_port"`
			Public    bool `json:"public"`
		}
		if err := decode(r, &b); err != nil {
			return nil, err
		}
		return m.AddPort(r.PathValue("id"), max(b.Port, b.GuestPort), b.Public)
	})
	h("DELETE /v1/vms/{id}/ports", func(r *http.Request) (any, error) {
		q := r.URL.Query().Get("port")
		if q == "" {
			q = r.URL.Query().Get("guest_port")
		}
		port, err := strconv.Atoi(q)
		if err != nil {
			return nil, errf(400, "?port= required")
		}
		return map[string]bool{"ok": true}, m.RemovePort(r.PathValue("id"), port)
	})
	h("GET /v1/vms/{id}/snapshots", func(r *http.Request) (any, error) {
		if v, err := m.get(r.PathValue("id")); err != nil || v.PendingCopy {
			if err == nil {
				err = errNotFound
			}
			return nil, err
		}
		return map[string]any{"snapshots": visibleSnapshots(m.Snapshots(r.PathValue("id")), r)}, nil
	})
	snapshot := func(r *http.Request) (any, error) {
		var b struct {
			Name           string `json:"name"`
			ReprovisionSSH bool   `json:"reprovision_ssh"`
		}
		if err := decode(r, &b); err != nil {
			return nil, err
		}
		pending := strings.HasSuffix(r.URL.Path, "/prepare")
		s, err := m.createSnapshotOpts(r.Context(), r.PathValue("id"), b.Name, pending, pending && b.ReprovisionSSH)
		if pending && err == nil && r.Context().Err() != nil { // as for a fork
			err = errors.Join(r.Context().Err(), m.DeleteSnapshot(s.VMID, s.ID))
		}
		return s, err
	}
	h("POST /v1/vms/{id}/snapshots", snapshot)
	h("POST /v1/vms/{id}/snapshots/prepare", snapshot)
	h("POST /v1/vms/{id}/snapshots/{sid}/release", func(r *http.Request) (any, error) {
		return m.releaseSnapshot(r.PathValue("id"), r.PathValue("sid"))
	})
	h("DELETE /v1/vms/{id}/snapshots/{sid}", func(r *http.Request) (any, error) {
		return map[string]bool{"ok": true}, m.DeleteSnapshot(r.PathValue("id"), r.PathValue("sid"))
	})
	h("GET /v1/snapshots", func(r *http.Request) (any, error) {
		return map[string]any{"snapshots": visibleSnapshots(m.snapshotsOfTeam(r.URL.Query().Get("team")), r)}, nil
	})
	h("POST /v1/snapshots/import", func(r *http.Request) (any, error) {
		q := r.URL.Query()
		return m.ImportSnapshot(r.Context(), r.Body, q.Get("team"), q.Get("name"), q.Get("image"), q.Get("size"))
	})
	h("POST /v1/snapshots", func(r *http.Request) (any, error) {
		var b struct {
			VMID string `json:"vm_id"`
			Name string `json:"name"`
		}
		if err := decode(r, &b); err != nil {
			return nil, err
		}
		return m.CreateSnapshot(r.Context(), b.VMID, b.Name)
	})
	h("DELETE /v1/snapshots/{sid}", func(r *http.Request) (any, error) {
		sid := r.PathValue("sid")
		m.mu.Lock()
		s, ok := m.snaps[sid]
		m.mu.Unlock()
		if !ok {
			return nil, errf(http.StatusNotFound, "snapshot not found")
		}
		return map[string]bool{"ok": true}, m.DeleteSnapshot(s.VMID, sid)
	})
	h("GET /v1/usage", func(r *http.Request) (any, error) { return m.usageHandler(r) })
	mux.HandleFunc("GET /v1/vms/{id}/snapshots/{sid}/download", m.exportHandler)
	mux.HandleFunc("GET /v1/snapshots/{sid}/export", m.exportHandler)
	mux.HandleFunc("POST /v1/vms/{id}/exec", m.execHandler)
	mux.HandleFunc("GET /v1/vms/{id}/files", m.getFileHandler)
	mux.HandleFunc("PUT /v1/vms/{id}/files", m.putFileHandler)
	mux.HandleFunc("GET /v1/events", m.eventsHandler)
	return mux
}

func visibleSnapshots(snaps []Snapshot, r *http.Request) []Snapshot {
	if r.URL.Query().Get("include_pending") == "true" {
		return snaps
	}
	visible := snaps[:0]
	for _, s := range snaps {
		if !s.PendingCopy {
			visible = append(visible, s)
		}
	}
	return visible
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	var ae *apiErr
	var ge *agentErr
	code := http.StatusInternalServerError
	errCode := ""
	switch {
	case errors.As(err, &ae):
		code = ae.code
		errCode = ae.kind
	case errors.As(err, &ge):
		code = ge.httpStatus()
		errCode = ge.errCode()
	default:
		log.Printf("api: %v", err)
	}
	body := map[string]string{"error": err.Error()}
	if errCode != "" {
		body["code"] = errCode
	}
	writeJSON(w, code, body)
}

// decode reads an optional JSON body (empty = zero value).
func decode(r *http.Request, v any) error {
	return decodeLimit(r, v, 1<<20)
}

func decodeLimit(r *http.Request, v any, maxBytes int64) error {
	err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxBytes)).Decode(v)
	if err != nil && !errors.Is(err, io.EOF) {
		return errf(400, "bad json: %v", err)
	}
	return nil
}

func (m *Manager) agentPass(r *http.Request, req any) (any, error) {
	sock, err := m.sock(r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	raw, _, err := agentRaw(r.Context(), sock, req)
	return raw, err
}

func validPath(p string) bool {
	return strings.HasPrefix(p, "/") && len(p) < 4096 && !strings.ContainsRune(p, 0)
}

type execReq struct {
	Argv     []string          `json:"argv"`
	Cmd      []string          `json:"cmd"` // alias used by boat-api
	Env      map[string]string `json:"env,omitempty"`
	Cwd      string            `json:"cwd,omitempty"`
	StdinB64 string            `json:"stdin_b64,omitempty"`
	TimeoutS int               `json:"timeout_s,omitempty"`
	TTY      bool              `json:"tty,omitempty"`
	User     string            `json:"user,omitempty"`
}

// execHandler streams the guest's exec reply lines verbatim as NDJSON.
func (m *Manager) execHandler(w http.ResponseWriter, r *http.Request) {
	var e execReq
	if err := decode(r, &e); err != nil {
		writeErr(w, err)
		return
	}
	if len(e.Argv) == 0 {
		e.Argv = e.Cmd
	}
	if e.TimeoutS <= 0 {
		e.TimeoutS = 600
	}
	if len(e.Argv) == 0 {
		writeErr(w, errf(400, "argv required"))
		return
	}
	if err := validEnv(e.Env); err != nil {
		writeErr(w, err)
		return
	}
	sock, err := m.sock(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(e.TimeoutS+30)*time.Second)
	defer cancel()
	id := r.PathValue("id")
	reset := m.resets.watch(id) // before the dial: a reset after it must not be missed
	req := map[string]any{"op": "exec", "argv": e.Argv, "env": e.Env, "cwd": e.Cwd, "stdin_b64": e.StdinB64,
		"timeout_s": e.TimeoutS, "tty": e.TTY, "session": newID("x-")}
	if e.User != "" {
		req["user"] = e.User
	}
	a, err := sendExec(ctx, sock, req)
	if err != nil {
		writeErr(w, errf(http.StatusBadGateway, "guest agent: %v", err))
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.WriteHeader(http.StatusOK)
	fl, _ := w.(http.Flusher)
	m.relayExec(ctx, id, sock, a, reset, req, func(raw []byte, final bool) error {
		if _, err := w.Write(append(raw, '\n')); err != nil {
			return err
		}
		if fl != nil {
			fl.Flush()
		}
		if final {
			m.touch(id)
		}
		return nil
	})
}

func (m *Manager) getFileHandler(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	if !validPath(path) {
		writeErr(w, errf(400, "path must be absolute"))
		return
	}
	sock, err := m.sock(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	a, err := dialAgent(r.Context(), sock)
	if err != nil {
		writeErr(w, errf(http.StatusBadGateway, "guest agent: %v", err))
		return
	}
	defer a.Close()
	if err := a.send(map[string]string{"op": "get_file", "path": path}); err != nil {
		writeErr(w, errf(http.StatusBadGateway, "guest agent: %v", err))
		return
	}
	started := false
	for {
		_, rep, err := a.recv()
		if err == nil && rep.Error != "" {
			err = &agentErr{msg: rep.Error, code: rep.Code}
		}
		var data []byte
		if err == nil {
			data, err = base64.StdEncoding.DecodeString(rep.Data)
		}
		if err != nil {
			if !started {
				writeErr(w, err)
			} // else: truncated body; the client sees a short read
			return
		}
		if !started {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.WriteHeader(http.StatusOK)
			started = true
		}
		if _, err := w.Write(data); err != nil || rep.EOF {
			return
		}
	}
}

// putFileHandler streams the body to the guest as put_file chunks. The agent writes
// them to <path>.boat-part and renames it into place on the chunk with last:true, so
// a body that ends early (client gone, Content-Length not met) must never send that
// chunk: it is refused, and the part file removed.
func (m *Manager) putFileHandler(w http.ResponseWriter, r *http.Request) {
	path, mode := r.URL.Query().Get("path"), r.URL.Query().Get("mode")
	if mode == "" {
		mode = "644"
	}
	if !validPath(path) || !reMode.MatchString(mode) {
		writeErr(w, errf(400, "path must be absolute, mode octal"))
		return
	}
	sock, err := m.sock(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	a, err := dialAgent(r.Context(), sock)
	if err != nil {
		writeErr(w, errf(http.StatusBadGateway, "guest agent: %v", err))
		return
	}
	defer a.Close()
	br := bufio.NewReaderSize(r.Body, fileChunk)
	buf := make([]byte, fileChunk)
	var off int64
	short := func(err error) {
		if off > 0 { // chunks went out: drop the part file. A client gone has canceled r's context.
			ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Second)
			defer cancel()
			if _, err := agentCall(ctx, sock, map[string]any{"op": "file_delete", "path": path + ".boat-part"}); err != nil {
				log.Printf("%s: put_file: remove %s.boat-part: %v", r.PathValue("id"), path, err)
			}
		}
		writeErr(w, errf(400, "short body: %d of %d bytes: %v", off, r.ContentLength, err))
	}
	for {
		n, rerr := readChunk(br, buf)
		if rerr != nil && rerr != io.EOF {
			off += int64(n)
			short(rerr)
			return
		}
		last := rerr == io.EOF
		if !last {
			if _, perr := br.Peek(1); perr == io.EOF {
				last = true
			} else if perr != nil {
				off += int64(n)
				short(perr)
				return
			}
		}
		if last && r.ContentLength >= 0 && off+int64(n) != r.ContentLength {
			off += int64(n)
			short(io.ErrUnexpectedEOF)
			return
		}
		req := map[string]any{"op": "put_file", "path": path, "mode": mode, "offset": off,
			"data_b64": base64.StdEncoding.EncodeToString(buf[:n]), "last": last}
		if err := a.send(req); err != nil {
			writeErr(w, errf(http.StatusBadGateway, "guest agent: %v", err))
			return
		}
		_, rep, err := a.recv()
		if err == nil && rep.Error != "" {
			err = &agentErr{msg: rep.Error, code: rep.Code}
		}
		if err != nil {
			writeErr(w, err)
			return
		}
		off += int64(n)
		if last {
			m.touch(r.PathValue("id"))
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": path, "bytes": off})
			return
		}
	}
}

// readChunk fills buf like io.ReadFull, but tells a clean end (io.EOF, possibly with
// n > 0) from a body that broke off (the server's io.ErrUnexpectedEOF, or any error).
func readChunk(r io.Reader, buf []byte) (int, error) {
	n := 0
	for n < len(buf) {
		k, err := r.Read(buf[n:])
		n += k
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

// eventsHandler: SSE. Resume with Last-Event-ID (or ?after=); filter ?team=.
func (m *Manager) eventsHandler(w http.ResponseWriter, r *http.Request) {
	after, _ := strconv.ParseInt(r.Header.Get("Last-Event-ID"), 10, 64)
	if a := r.URL.Query().Get("after"); a != "" {
		after, _ = strconv.ParseInt(a, 10, 64)
	}
	team := r.URL.Query().Get("team")
	backlog, ch, cancel := m.ev.subscribe(after)
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	fl, _ := w.(http.Flusher)
	send := func(e Event) bool {
		if team != "" && e.Team != team {
			return true
		}
		b, _ := json.Marshal(e)
		_, err := fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", e.Seq, e.Type, b)
		if fl != nil {
			fl.Flush()
		}
		return err == nil
	}
	for _, e := range backlog {
		if !send(e) {
			return
		}
	}
	if fl != nil {
		fl.Flush()
	}
	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case e, ok := <-ch:
			if !ok || !send(e) {
				return
			}
		case <-tick.C:
			if _, err := io.WriteString(w, ": keepalive\n\n"); err != nil {
				return
			}
			if fl != nil {
				fl.Flush()
			}
		}
	}
}

func (m *Manager) usageHandler(r *http.Request) (any, error) {
	var since time.Time
	if s := r.URL.Query().Get("since"); s != "" {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			since = time.Unix(n, 0).UTC()
		} else if since, err = time.Parse(time.RFC3339, s); err != nil {
			return nil, errf(400, "since: RFC 3339 or unix seconds")
		}
	}
	if id := r.URL.Query().Get("vm_id"); id != "" {
		team := r.URL.Query().Get("team")
		if team == "" {
			return nil, errf(400, "vm_id requires team")
		}
		var until time.Time
		if v := r.URL.Query().Get("until"); v != "" {
			if n, err := strconv.ParseInt(v, 10, 64); err == nil {
				until = time.Unix(n, 0).UTC()
			} else if until, err = time.Parse(time.RFC3339Nano, v); err != nil {
				return nil, errf(400, "until: RFC 3339 or unix seconds")
			}
		}
		if !until.IsZero() && !until.After(since) {
			return nil, errf(400, "until must be after since")
		}
		return m.VMUsageWindow(team, id, since, until)
	}
	if r.URL.Query().Has("until") {
		return nil, errf(400, "until requires vm_id and team")
	}
	rep, err := m.Usage(since)
	if team := r.URL.Query().Get("team"); err == nil && team != "" {
		rep.VMs = filter(rep.VMs, func(v vmUsage) bool { return v.Team == team })
		rep.Snapshots = filter(rep.Snapshots, func(s snapUsage) bool { return s.Team == team })
		rep.Teams = filter(rep.Teams, func(t teamUsage) bool { return t.Team == team })
		rep.Storage = filter(rep.Storage, func(t teamStorage) bool { return t.Team == team })
		rep.Disk = nil // host-wide: not for tenants
	}
	return rep, err
}

func filter[T any](xs []T, keep func(T) bool) []T {
	out := []T{}
	for _, x := range xs {
		if keep(x) {
			out = append(out, x)
		}
	}
	return out
}
