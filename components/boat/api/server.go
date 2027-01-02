package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Config struct {
	SSHPolicyUsers      []string // explicitly allowed installed/verified OS login names
	SSHPolicyHelperFile string   // guest policy helper artifact, never tenant supplied
	SSHUser             string
	SSHJump             string // optional user@host:port bastion returned to clients
	DesktopURL          string // base URL of the desktop gateway; empty disables /desktop
	DesktopKey          []byte
	DesktopTTL          time.Duration
	Images              []string
	AllowPrivateHook    bool // permit webhook targets on loopback/private nets (dev/tests)
	MaxFileBytes        int64
	JumpKeysFile        string            // legacy jump file to clear; never populated
	MaxKeysPerTeam      int               // 0 = unlimited
	MaxHooksPerTeam     int               // 0 = unlimited
	AIProxyURL          string            // what VMs use to reach the AI proxy; empty = no proxy
	AIUpstreams         map[string]string // provider base URL overrides (tests)
	PublicURL           string            // public base URL of this API, for signed snapshot links
	MaxImportBytes      int64
	VMDomain            string // port routes are <port>-<vmid>.<VMDomain> (scheme optional, default https)
	VMAPIURL            string // this API as VMs reach it (BOAT_URL in the guest); empty = PublicURL
	PortURLTTL          time.Duration
	BodyTimeout         time.Duration       // request body read deadline on non-stream routes (0 = default)
	UploadIdleTimeout   time.Duration       // per-read progress deadline on uploads/imports (0 = default 30s)
	UploadMaxDuration   time.Duration       // total duration cap on uploads/imports (0 = default 2h)
	HookDeny            []netip.Prefix      // more webhook targets to refuse (the VM pool's prefixes)
	ProviderModels      map[string][]string // agent -> models listed by GET /api/v1/provider-models
}

type server struct {
	store              *Store
	keys               *Keyring
	boatd              *boatdClient
	limiter            *limiter  // per key
	teamLim            *limiter  // per team (all keys of a team share it)
	aiLim              *limiter  // AI proxy requests per VM
	streams            *inflight // long responses per team
	teamAll            *inflight // every authenticated request per team (bounds buffered bodies)
	uploads            *inflight // uploads and imports per team
	aiInflight         *inflight // AI proxy requests per VM
	teamOTel           *inflight // per-team OTLP export goroutines
	aiMeter            *aiMeter
	aiClient           *http.Client
	otel               *otelExporter // nil = no instance export
	ctx                context.Context
	keyUse             sync.Map // key id -> *keyUsage
	audit              *auditLog
	hooks              *dispatcher
	cfg                Config
	mux                *http.ServeMux
	sshCleanupMu       sync.Mutex
	sshCleanupRunning  bool
	sshCleanupDirty    bool
	sshCleanupScope    jumpReattestScope
	sshDeferredVMs     map[string]bool // non-running VMs deferred from periodic expiry retry until they start/delete
	sshCleanupTimer    *time.Timer
	sshCleanupDebounce time.Duration // 0 = defaultJumpSyncDebounce
	vmCreates          vmLifecycleGate
	reconcileMu        sync.Mutex
	reconcileActive    map[string]bool
	reconcileDirty     map[string]string // vmID -> latest team ("" if unknown)
	attestedMu         sync.Mutex
	attestedEpoch      map[string]string
	inFlightPolicy     map[string]int
	pendingEpochs      map[string]map[string]bool // boot epochs with a policy push in flight
	helperMu           sync.Mutex
	helperPath         string
	helperModNano      int64
	helperSize         int64
	helperBytes        []byte
	// routeTable lists every registered "METHOD /path" (OpenAPI drift test).
	routeTable []string
	// routeScopes maps every authenticated pattern to its scope ("" = any key);
	// callNative checks it so a compat route never reaches past its caller.
	routeScopes map[string]string
	onNative    func(pattern string, p *principal)                // scope test: each native call that ran
	observe     func(pattern string, r *http.Request, status int) // OpenAPI drift test
	idem        idemCache                                         // boat.dev Idempotency-Key (compat_idem.go)
	deletions   deletions                                         // boat.dev deletion operations (compat.go)
	stops       stopOps                                           // boat.dev stop operations (compat_stops.go)
	// drawCompatID draws a bx_ id candidate (tests force collisions); nil = random.
	drawCompatID func() string
	// streamRecheck overrides streamRecheckEvery (tests); 0 = default.
	streamRecheck time.Duration
}

// ---- scopes and roles ----

var allScopes = []string{"vms:read", "vms:write", "exec", "admin"}

func roleScopes(role string) []string {
	switch role {
	case "owner", "admin":
		return allScopes
	case "member":
		return []string{"vms:read", "vms:write", "exec"}
	}
	return nil
}

func validRole(r string) bool { return r == "owner" || r == "admin" || r == "member" }

type principal struct {
	Key    *APIKey
	KeyGen int64
	User   *User
	Team   *Team
	Role   string
	Scopes []string // key scopes ∩ role scopes
	// Identity of the secret actually authenticated, including overlap secrets.
	// Keep no raw bearer secret; compatibility calls forward this principal.
	credentialSalt, credentialHash string
	// Operator is the instance operator (set by admin init); only operators
	// create or delete teams. Still limited by the key's admin scope.
	Operator bool
	// VMID: a VM's own token (selftoken.go); it reaches only that VM's routes.
	VMID string
}

func keyGenValid(k *APIKey, gen int64, now time.Time) bool {
	if k == nil {
		return false
	}
	if gen == k.Gen {
		return true
	}
	return gen == k.Gen-1 && k.PrevHash != "" && k.PrevUntil != nil && !k.PrevUntil.IsZero() && now.Before(*k.PrevUntil)
}

func (p *principal) has(scope string) bool { return slices.Contains(p.Scopes, scope) }

func effectiveScopes(keyScopes []string, role string) []string {
	rs := roleScopes(role)
	if len(keyScopes) == 0 {
		return rs
	}
	var out []string
	for _, s := range keyScopes {
		if slices.Contains(rs, s) {
			out = append(out, s)
		}
	}
	return out
}

// authenticate resolves a bearer token to a principal, or nil.
func (s *server) authenticate(header string) *principal {
	tok, ok := strings.CutPrefix(header, "Bearer ")
	if !ok {
		return nil
	}
	if strings.HasPrefix(strings.TrimSpace(tok), sshLookupPrefix) {
		return nil
	}
	if strings.HasPrefix(tok, selfTokenPrefix) {
		return s.authenticateSelf(strings.TrimSpace(tok))
	}
	id, secret, ok := ParseToken(strings.TrimSpace(tok))
	if !ok {
		return nil
	}
	st := s.store.Snapshot()
	now := time.Now()
	k := st.Keys[id]
	if k == nil || (k.Expires != nil && !now.Before(*k.Expires)) {
		return nil
	}
	salt, hash, keyGen := k.Salt, k.Hash, k.Gen
	got := s.keys.HashSecret(k.Salt, secret)
	if subtle.ConstantTimeCompare([]byte(got), []byte(k.Hash)) != 1 {
		// Rotation overlap: the previous secret works until PrevUntil.
		if k.PrevHash == "" || k.PrevUntil == nil || k.PrevUntil.IsZero() || !now.Before(*k.PrevUntil) ||
			subtle.ConstantTimeCompare([]byte(s.keys.HashSecret(k.PrevSalt, secret)), []byte(k.PrevHash)) != 1 {
			return nil
		}
		salt, hash, keyGen = k.PrevSalt, k.PrevHash, k.Gen-1
	}
	if !keyGenValid(k, keyGen, now) {
		return nil
	}
	u, t := st.Users[k.UserID], st.Teams[k.TeamID]
	if u == nil || t == nil {
		return nil
	}
	role := t.role(u.ID)
	if role == "" {
		return nil
	}
	return &principal{Key: k, KeyGen: keyGen, User: u, Team: t, Role: role, Scopes: effectiveScopes(k.Scopes, role), Operator: u.Operator, credentialSalt: salt, credentialHash: hash}
}

// currentKeyPrincipal resolves the authenticated credential against the state
// being committed. It must run inside the same transaction as the key mint.
func currentKeyPrincipal(st *State, p *principal, now time.Time) *principal {
	if p == nil || p.VMID != "" || p.Key == nil || p.User == nil || p.Team == nil || p.credentialHash == "" {
		return nil
	}
	k := st.Keys[p.Key.ID]
	if k == nil || k.UserID != p.User.ID || k.TeamID != p.Team.ID ||
		(k.Expires != nil && !now.Before(*k.Expires)) ||
		(p.Key.Expires != nil && !now.Before(*p.Key.Expires)) {
		return nil
	}
	matches := func(salt, hash string) bool {
		return salt != "" && hash != "" && salt == p.credentialSalt && subtle.ConstantTimeCompare([]byte(hash), []byte(p.credentialHash)) == 1
	}
	var curGen int64
	switch {
	case matches(k.Salt, k.Hash):
		curGen = k.Gen
	case k.PrevHash != "" && k.PrevUntil != nil && !k.PrevUntil.IsZero() && now.Before(*k.PrevUntil) && matches(k.PrevSalt, k.PrevHash):
		curGen = k.Gen - 1
	default:
		return nil
	}
	if curGen != p.KeyGen || !keyGenValid(k, curGen, now) {
		return nil
	}
	u, team := st.Users[k.UserID], st.Teams[k.TeamID]
	if u == nil || team == nil || team.role(u.ID) == "" {
		return nil
	}
	role := team.role(u.ID)
	scopes := slices.Clone(effectiveScopes(k.Scopes, role))
	scopes = slices.DeleteFunc(scopes, func(sc string) bool { return !p.has(sc) })
	return &principal{Key: k, KeyGen: curGen, User: u, Team: team, Role: role, Scopes: scopes, credentialSalt: p.credentialSalt, credentialHash: p.credentialHash, Operator: p.Operator && u.Operator}
}

// principalAliveIn revalidates either an API-key principal or a VM self-token
// principal against st at now, returning (resolved, 0, "", "") on success or
// (nil, httpStatus, code, message) when revoked or missing scope.
func principalAliveIn(st *State, p *principal, scope string, now time.Time) (*principal, int, string, string) {
	if p == nil || p.Key == nil || p.Team == nil {
		return nil, 401, "unauthorized", "invalid or expired api key"
	}
	if p.VMID != "" {
		if !keyAliveIn(st, p.Key.ID, p.Team.ID, "", now) {
			return nil, 401, "unauthorized", "invalid or expired api key"
		}
		if scope != "" && (!p.has(scope) || !keyAliveIn(st, p.Key.ID, p.Team.ID, scope, now)) {
			return nil, 403, "forbidden", "key requires scope " + scope
		}
		return p, 0, "", ""
	}
	cur := currentKeyPrincipal(st, p, now)
	if cur == nil {
		return nil, 401, "unauthorized", "invalid or expired api key"
	}
	if scope != "" && (!cur.has(scope) || !p.has(scope)) {
		return nil, 403, "forbidden", "key requires scope " + scope
	}
	return cur, 0, "", ""
}

type authError struct {
	status    int
	code, msg string
}

func (e *authError) Error() string { return e.msg }

func requirePrincipalIn(st *State, p *principal, scope string, now time.Time) (*principal, error) {
	cur, status, code, msg := principalAliveIn(st, p, scope, now)
	if cur == nil {
		return nil, &authError{status: status, code: code, msg: msg}
	}
	return cur, nil
}

func (s *server) revalidatePrincipal(w http.ResponseWriter, r *http.Request, p *principal, scope string) *principal {
	cur, status, code, msg := principalAliveIn(s.store.Snapshot(), p, scope, time.Now())
	if cur == nil {
		writeErr(w, r, status, code, msg)
		return nil
	}
	return cur
}

// ---- rate limiting: token bucket per key ----

type limiter struct {
	mu      sync.Mutex
	rate    float64 // tokens per second
	burst   float64
	buckets map[string]*bucket
	now     func() time.Time
	swept   time.Time
}

const limiterSweepEvery = time.Minute

type bucket struct {
	tokens float64
	last   time.Time
}

func newLimiter(rate, burst float64) *limiter {
	return &limiter{rate: rate, burst: burst, buckets: map[string]*bucket{}, now: time.Now}
}

// allow takes one token; when empty it reports how long until one is available.
func (l *limiter) allow(key string) (bool, time.Duration) {
	if l == nil || l.rate <= 0 {
		return true, 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.swept) >= limiterSweepEvery {
		l.sweep(now)
	}
	b := l.buckets[key]
	if b == nil {
		if len(l.buckets) >= maxRateBuckets {
			l.sweep(now)
			if len(l.buckets) >= maxRateBuckets {
				var oldestKey string
				var oldestTime time.Time
				for k, cur := range l.buckets {
					if oldestKey == "" || cur.last.Before(oldestTime) {
						oldestKey, oldestTime = k, cur.last
					}
				}
				if oldestKey != "" {
					delete(l.buckets, oldestKey)
				}
			}
		}
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}
	b.tokens = min(l.burst, b.tokens+now.Sub(b.last).Seconds()*l.rate)
	b.last = now
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	return false, time.Duration((1 - b.tokens) / l.rate * float64(time.Second))
}

// peek reports a key's whole tokens left and the time until its bucket is full.
func (l *limiter) peek(key string) (int, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	tokens := l.burst
	if b := l.buckets[key]; b != nil {
		tokens = min(l.burst, b.tokens+l.now().Sub(b.last).Seconds()*l.rate)
	}
	return int(tokens), time.Duration((l.burst - tokens) / l.rate * float64(time.Second))
}

// rateLimitHeaders sets boat.dev's RateLimit-Policy (every limit) and
// RateLimit (the one with the fewest requests left), IETF draft syntax:
//
//	RateLimit-Policy: "key";q=<burst>;w=<seconds to refill>, "team";…
//	RateLimit: "team";r=<left>;t=<seconds until full>
func (s *server) rateLimitHeaders(w http.ResponseWriter, p *principal) {
	var policies []string
	best, bestLeft := "", -1
	for _, x := range []struct {
		name string
		l    *limiter
		key  string
	}{{"key", s.limiter, p.Key.ID}, {"team", s.teamLim, p.Team.ID}} {
		if x.l == nil || x.l.rate <= 0 {
			continue
		}
		window := int(math.Ceil(x.l.burst / x.l.rate))
		policies = append(policies, fmt.Sprintf("%q;q=%d;w=%d", x.name, int(x.l.burst), window))
		left, reset := x.l.peek(x.key)
		if bestLeft < 0 || left < bestLeft {
			best, bestLeft = fmt.Sprintf("%q;r=%d;t=%d", x.name, left, int(math.Ceil(reset.Seconds()))), left
		}
	}
	if len(policies) > 0 {
		w.Header().Set("RateLimit-Policy", strings.Join(policies, ", "))
		w.Header().Set("RateLimit", best)
	}
}

// rateLimitedOps: boat.dev declares RateLimit headers on these answers (and every 429).
var rateLimitedOps = map[string]bool{
	"POST " + compatPrefix + "sandboxes":             true,
	"POST " + compatPrefix + "sandboxes/{id}/fork":   true,
	"POST " + compatPrefix + "sandboxes/{id}/resume": true,
}

// sweep drops refilled buckets: a new one would start the same, and keys can be
// client IPs on the public snapshot link. Caller holds l.mu.
func (l *limiter) sweep(now time.Time) {
	l.swept = now
	for k, b := range l.buckets {
		if b.tokens+now.Sub(b.last).Seconds()*l.rate >= l.burst {
			delete(l.buckets, k)
		}
	}
}

// ---- audit log ----

type auditLog struct {
	mu sync.Mutex
	w  io.Writer
}

type auditEntry struct {
	Time      time.Time `json:"ts"`
	RequestID string    `json:"request_id"`
	KeyID     string    `json:"key_id,omitempty"`
	UserID    string    `json:"user_id,omitempty"`
	TeamID    string    `json:"team_id,omitempty"`
	Method    string    `json:"method"`
	Path      string    `json:"path"`
	Query     string    `json:"query,omitempty"` // e.g. the file path of a file read
	Status    int       `json:"status"`
	RemoteIP  string    `json:"remote_ip"`
	Forwarded string    `json:"forwarded_for,omitempty"`
	Millis    int64     `json:"ms"`
}

func (a *auditLog) write(e auditEntry) {
	if a == nil || a.w == nil {
		return
	}
	b, _ := json.Marshal(e)
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, err := a.w.Write(append(b, '\n')); err != nil {
		log.Printf("audit write: %v", err)
	}
}

// ---- request plumbing ----

type ctxKey struct{}

type reqInfo struct {
	id       string
	p        *principal
	audit    bool     // audit even though it is a GET (sensitive read)
	pattern  string   // the matched route, for traces and the OpenAPI drift test
	vmOK     bool     // ownVM passed, so a later boatd 404 is about something else
	vm       VM       // what ownVM fetched, reused within the request
	compatID string   // the bx_ id an /api/v1 path named (compatResolve)
	idemVMs  []string // native VM ids created by an idempotent compat call
}

// baseCtx outlives requests (env builds).
func (s *server) baseCtx() context.Context {
	if s.ctx != nil {
		return s.ctx
	}
	return context.Background()
}

func constEq(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// keyUsage is in-memory per process: requests since start and the last use.
type keyUsage struct {
	requests atomic.Int64
	last     atomic.Int64
}

func info(r *http.Request) *reqInfo { return r.Context().Value(ctxKey{}).(*reqInfo) }

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// ServeHTTP adds a request id, then audits every mutating or failed-auth request.
func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	rid := r.Header.Get("X-Request-Id")
	if rid == "" || len(rid) > 64 {
		rid = "req_" + randHex(8)
	}
	ri := &reqInfo{id: rid}
	w.Header().Set("X-Request-Id", rid)
	var cw *compatWriter
	if strings.HasPrefix(r.URL.Path, compatPrefix) { // boat.dev's error envelope
		cw = &compatWriter{ResponseWriter: w, rid: rid}
		w = cw
	}
	sw := &statusWriter{ResponseWriter: w}
	traceID, parent := traceIDs(r.Header.Get("Traceparent"))
	s.mux.ServeHTTP(sw, r.WithContext(context.WithValue(r.Context(), ctxKey{}, ri)))
	if cw != nil {
		cw.finish()
	}
	if s.otel != nil {
		attrs := map[string]any{"http.request.method": r.Method, "http.route": ri.pattern, "http.response.status_code": sw.status, "boat.request_id": rid}
		if ri.p != nil {
			attrs["boat.team_id"] = ri.p.Team.ID
		}
		s.otel.span(traceID, parent, orDefault(ri.pattern, r.Method+" unmatched"), start, time.Now(), sw.status, attrs)
	}
	if s.observe != nil {
		s.observe(ri.pattern, r, sw.status)
	}
	if r.Method == http.MethodGet && !ri.audit && sw.status != http.StatusUnauthorized &&
		sw.status != http.StatusForbidden && sw.status != http.StatusTooManyRequests {
		return
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	e := auditEntry{Time: start.UTC(), RequestID: rid, Method: r.Method, Path: auditPath(r), Query: r.URL.RawQuery, Status: sw.status,
		RemoteIP: ip, Forwarded: r.Header.Get("X-Forwarded-For"), Millis: time.Since(start).Milliseconds()}
	if ri.p != nil {
		e.KeyID, e.UserID, e.TeamID = ri.p.Key.ID, ri.p.User.ID, ri.p.Team.ID
	}
	s.audit.write(e)
}

// auditPath keeps a signed link's secret code out of the log.
func auditPath(r *http.Request) string {
	if strings.HasPrefix(r.URL.Path, "/v1/snapshot-links/") {
		return "/v1/snapshot-links/REDACTED/download"
	}
	if strings.HasPrefix(r.URL.Path, fileDownloadPath) {
		return fileDownloadPath + "REDACTED"
	}
	if strings.HasPrefix(r.URL.Path, fileUploadPath) {
		return fileUploadPath + "REDACTED"
	}
	return r.URL.Path
}

type handlerFunc func(w http.ResponseWriter, r *http.Request, p *principal)

// route registers an authenticated, rate-limited handler requiring scope ("" = any key).
// auditedReads are GETs that disclose data or grant access, so they are
// audited like writes.
var auditedReads = map[string]bool{
	"GET /v1/vms/{id}/files":                                          true,
	"GET /v1/vms/{id}/desktop":                                        true,
	"GET /v1/vms/{id}/ports/{port}/url":                               true,
	"GET /v1/secrets":                                                 true,
	"GET /v1/keys":                                                    true,
	"GET /v1/webhooks/{id}/deliveries":                                true,
	"GET /v1/vms/{id}/files/list":                                     true,
	"GET /v1/vms/{id}/files/search":                                   true,
	"GET /v1/vms/{id}/files/info":                                     true,
	"GET /v1/vms/{id}/commands/{cid}/logs":                            true,
	"GET /v1/vms/{id}/prompts/{pid}/logs":                             true,
	"GET /v1/vms/{id}/snapshots/{sid}/download":                       true,
	"GET /v1/vms/{id}/snapshots/{sid}/shares":                         true,
	"GET /v1/ai/credentials":                                          true,
	"GET /v1/telemetry":                                               true,
	"GET /api/v1/snapshots/{sid}/download":                            true,
	"GET /api/v1/sandboxes/{id}/desktop":                              true,
	"GET /api/v1/sandboxes/{id}/files":                                true,
	"GET /api/v1/sandboxes/{id}/files/list":                           true,
	"GET /api/v1/sandboxes/{id}/artifacts":                            true,
	"GET /api/v1/sandboxes/{id}/commands/{cid}/logs":                  true,
	"GET /api/v1/sandboxes/{id}/command-history/{cid}/logs":           true,
	"GET /api/v1/sandboxes/{id}/commands/{pid}/stream":                true,
	"GET /api/v1/sandboxes/{id}/events":                               true,
	"GET /api/v1/api-keys":                                            true,
	"GET /api/v1/secrets":                                             true,
	"GET /api/v1/credential-profiles":                                 true,
	"GET /api/v1/credential-profiles/{profile}/accounts/{credential}": true,
	"GET /api/v1/telemetry":                                           true,
}

// streamRoutes hold a connection for as long as the guest or client keeps it open.
var streamRoutes = map[string]bool{
	"POST /v1/vms/{id}/exec":                                true,
	"POST /api/v1/sandboxes/{id}/commands":                  true,
	"GET /api/v1/sandboxes/{id}/files":                      true,
	"GET /api/v1/sandboxes/{id}/commands/{pid}/stream":      true,
	"GET /api/v1/sandboxes/{id}/commands/{cid}/logs":        true,
	"GET /api/v1/sandboxes/{id}/command-history/{cid}/logs": true,
	"GET /api/v1/sandboxes/{id}/artifacts":                  true,
	"POST /v1/vms/{id}/prompt":                              true,
	"GET /v1/events":                                        true,
	"GET /v1/vms/{id}/commands/{cid}/logs":                  true,
	"GET /v1/vms/{id}/prompts/{pid}/logs":                   true,
	"GET /v1/vms/{id}/files":                                true,
	"GET /v1/vms/{id}/snapshots/{sid}/download":             true,
}

var uploadRoutes = map[string]bool{
	"PUT /v1/vms/{id}/files":           true,
	"PUT /api/v1/sandboxes/{id}/files": true,
	"POST /v1/snapshots/import":        true,
	"POST /v1/snapshots/import-share":  true,
}

// holdSlot takes pattern's per-team slot; false means it already answered 429.
func (s *server) holdSlot(w http.ResponseWriter, r *http.Request, pattern, team string) (func(), bool) {
	lim := s.streams
	switch {
	case uploadRoutes[pattern]:
		lim = s.uploads
	case !streamRoutes[pattern]:
		return func() {}, true
	}
	return s.acquireOr429(w, r, lim, team)
}

func (s *server) acquireOr429(w http.ResponseWriter, r *http.Request, lim *inflight, key string) (func(), bool) {
	release, ok := lim.acquire(key)
	if !ok {
		w.Header().Set("Retry-After", "5")
		writeErr(w, r, http.StatusTooManyRequests, "too_many_in_flight", "too many open streams or uploads for this team; wait for one to finish")
	}
	return release, ok
}

// handle registers an unauthenticated route.
func (s *server) handle(pattern string, h http.HandlerFunc) {
	s.routeTable = append(s.routeTable, pattern)
	s.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		info(r).pattern = pattern
		h(w, r)
	})
}

func (s *server) route(pattern, scope string, h handlerFunc) {
	s.routeTable = append(s.routeTable, pattern)
	if s.routeScopes == nil {
		s.routeScopes = map[string]string{}
	}
	s.routeScopes[pattern] = scope
	audit := auditedReads[pattern]
	s.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		info(r).audit = audit
		info(r).pattern = pattern
		p := s.authenticate(r.Header.Get("Authorization"))
		if p != nil && (strings.Contains(pattern, " "+compatPrefix) || strings.Contains(pattern, " /v1/vms/{id}")) && !s.compatResolve(w, r, p) {
			return // bx_ id of no VM of this team: 404 (before the VM token check, which needs the VM id)
		}
		if p != nil && p.VMID != "" && !selfAllowed(pattern, r, p.VMID) {
			// Like another team's VM: nothing to see here.
			writeErr(w, r, http.StatusNotFound, "not_found", "not found")
			return
		}
		if p == nil {
			w.Header().Set("WWW-Authenticate", `Bearer realm="boat"`)
			writeErr(w, r, http.StatusUnauthorized, "unauthorized", "missing or invalid API key")
			return
		}
		info(r).p = p
		s.countKeyUse(p.Key.ID)
		if ok, wait := s.limiter.allow(p.Key.ID); !ok {
			s.rateLimitHeaders(w, p)
			w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
			writeErr(w, r, http.StatusTooManyRequests, "rate_limited", "rate limit exceeded for this key")
			return
		}
		if ok, wait := s.teamLim.allow(p.Team.ID); !ok {
			s.rateLimitHeaders(w, p)
			w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
			writeErr(w, r, http.StatusTooManyRequests, "rate_limited", "rate limit exceeded for this team")
			return
		}
		if rateLimitedOps[pattern] {
			s.rateLimitHeaders(w, p)
		}
		if scope != "" && !p.has(scope) {
			writeErr(w, r, http.StatusForbidden, "forbidden", "key lacks scope "+scope)
			return
		}
		if s.refuseSelfNoEnv(w, r, p, pattern) {
			return
		}
		releaseAll, ok := s.acquireOr429(w, r, s.teamAll, p.Team.ID)
		if !ok {
			return
		}
		defer releaseAll()
		release, ok := s.holdSlot(w, r, pattern, p.Team.ID)
		if !ok {
			return
		}
		defer release()
		if !s.guardBody(w, r, p, pattern) {
			return
		}
		// Only after guardBody's ownership check: a non-owner must not be able to
		// flip another VM's "policy in flight" flag (it relaxes the guest SSH
		// lookup's attested-epoch proof).
		if pattern == "POST /v1/vms/{id}/ssh" {
			if id := r.PathValue("id"); id != "" {
				s.enterPolicy(id)
				defer s.leavePolicy(id)
			}
		}
		if isStreamRequest(pattern, r) {
			var stop func()
			r, stop = s.watchStream(r, p, scope)
			defer stop()
		}
		h(w, r, p)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, r *http.Request, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{
		"code": code, "message": msg, "request_id": info(r).id,
	}})
}

// upstreamError classifies a boatd failure into a client-safe status, code and message
// without leaking internal URLs, host paths or raw errors.
func upstreamError(vmOK bool, err error) (status int, code, msg, retryAfter string, logMsg string) {
	var be *boatdError
	if errors.As(err, &be) {
		bmsg := be.message()
		if strings.HasPrefix(bmsg, guestPrefix) {
			// The VM's own agent refused: strip the internal prefix and keep the
			// guest's message. Real boatd maps structured guest codes to 4xx.
			clean := strings.TrimPrefix(bmsg, guestPrefix)
			switch {
			case be.Status == http.StatusUnprocessableEntity || be.code() == "unsupported" || be.code() == "not_supported":
				return http.StatusUnprocessableEntity, "not_supported", clean, "", ""
			case be.Status == http.StatusBadRequest:
				return http.StatusBadRequest, "bad_request", clean, "", ""
			case be.Status == http.StatusForbidden:
				return http.StatusForbidden, "permission_denied", clean, "", ""
			case be.Status == http.StatusNotFound:
				return http.StatusNotFound, "not_found", clean, "", ""
			case be.Status == http.StatusConflict:
				return http.StatusConflict, "conflict", clean, "", ""
			case be.Status/100 == 4:
				return be.Status, "bad_request", clean, "", ""
			default:
				st, c := guestStatus(bmsg)
				return st, c, clean, "", ""
			}
		}
		if nsCode, nsMsg := be.notStopped(); nsCode != "" {
			return http.StatusInsufficientStorage, nsCode, nsMsg, "", err.Error()
		}
		switch {
		case be.Status == http.StatusNotFound && vmOK:
			return 404, "not_found", "not found", "", ""
		case be.Status == http.StatusNotFound:
			return 404, "not_found", "vm not found", "", ""
		case be.Status == http.StatusTooManyRequests:
			return 429, "quota_exceeded", bmsg, "", ""
		case be.Status == http.StatusConflict:
			return 409, "conflict", bmsg, "", ""
		case be.Status == http.StatusServiceUnavailable && (be.code() == "no_ready_machine" || be.code() == "host_capacity"):
			// The host is full (or, with fail_fast, still starting): the caller may retry later.
			return 503, be.code(), bmsg, "10", ""
		case be.Status == http.StatusGatewayTimeout && be.code() == "resize_timeout":
			// The disk is grown on the host, the guest's resize2fs did not finish: the
			// same disk_gib again retries it (PROTOCOL.md resize).
			return 504, "resize_timeout", bmsg, "", ""
		case be.Status/100 == 4:
			return be.Status, "bad_request", bmsg, "", ""
		default:
			return http.StatusBadGateway, "upstream_error", "vm manager error", "", err.Error()
		}
	}
	return http.StatusBadGateway, "upstream_unavailable", "vm manager unavailable", "", "boatd: " + err.Error()
}

// writeUpstream maps a boatd failure to a client error without leaking internals.
func writeUpstream(w http.ResponseWriter, r *http.Request, err error) {
	status, code, msg, retryAfter, logMsg := upstreamError(info(r).vmOK, err)
	if logMsg != "" {
		log.Printf("%s: %s", info(r).id, logMsg)
	}
	if retryAfter != "" {
		w.Header().Set("Retry-After", retryAfter)
	}
	writeErr(w, r, status, code, msg)
}

// guestPrefix marks boatd's 502 for an error the guest agent answered.
const guestPrefix = "guest agent: "

// guestStatus classifies a guest agent refusal (boat-agent.py's OpError).
func guestStatus(msg string) (int, string) {
	m := strings.ToLower(msg)
	switch {
	case strings.Contains(m, "not installed in this image"):
		return http.StatusUnprocessableEntity, "not_supported"
	case strings.Contains(m, "session exists"),
		strings.Contains(m, "command is not running"),
		strings.Contains(m, "already exists"),
		strings.Contains(m, " exists; set overwrite"),
		strings.Contains(m, "file exists"),
		strings.Contains(m, "directory not empty"),
		strings.Contains(m, "non-empty directory"),
		strings.Contains(m, "is a directory; delete it first"):
		return http.StatusConflict, "conflict"
	case strings.Contains(m, " must be "),
		strings.Contains(m, ": bad "),
		strings.Contains(m, "unknown op"),
		strings.Contains(m, "refusing to delete"),
		strings.Contains(m, "not a directory"),
		strings.Contains(m, "is a directory"),
		strings.Contains(m, "must not be negative"),
		strings.Contains(m, "no such user"):
		return http.StatusBadRequest, "bad_request"
	}
	return http.StatusBadGateway, "guest_error"
}

const maxJSONBody = 1 << 20

// decodeHook lets the OpenAPI drift test see each route's request struct.
var decodeHook func(r *http.Request, v any)

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if decodeHook != nil {
		decodeHook(r, v)
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		writeErr(w, r, http.StatusBadRequest, "invalid_json", err.Error())
		return false
	}
	return true
}
