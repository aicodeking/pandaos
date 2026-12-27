package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// ---- spare VMs (warmSpares) ----
//
// A create from a warm template still restores it, and the guest then faults in every
// page it touches. A spare is a VM that did both ahead of time: restored from the
// template for one team, image and size, it ran a create's guest steps once and idles.
// The team's next such create takes it over and only sets its name, identity and policy.
//
// Until then a spare is a PendingCopy that never reached Running: no API lists or opens
// it, its network is quarantined, it is not billed, and a boatd that finds one after a
// crash kills it. It lives in its team's own storage, holds no credential and no env,
// counts in admission like any active VM, and is dropped whenever admission refuses
// something real. The CRNG reseed and the identity are done when it is taken, exactly as
// for a restored VM. It leaves the pool before anything else happens to it, so it is
// never handed out twice.

const (
	spareDelay   = 2 * time.Second  // without any operation, before a spare is built
	spareMaxWait = 30 * time.Second // on a host that is never quiet
	spareMaxIdle = 10 * time.Minute // a team that stopped creating pays no RAM

	spareCPUWeight = "1"   // of a spare's cgroup: building one takes CPU nobody else wants
	vmCPUWeight    = "100" // the kernel's default, which every other VM has
)

type spareKey struct{ team, image, size string }

type spare struct {
	id    string
	stamp string // of the template it came from
	made  time.Time
}

type sparePool struct {
	mu       sync.Mutex
	ready    map[spareKey]spare
	building map[spareKey]bool
	closed   bool
	cancel   context.CancelFunc
	ctx      context.Context
	wg       sync.WaitGroup
	delay    time.Duration
}

func newSparePool() *sparePool {
	ctx, cancel := context.WithCancel(context.Background())
	return &sparePool{ready: map[spareKey]spare{}, building: map[spareKey]bool{}, ctx: ctx, cancel: cancel, delay: spareDelay}
}

// pop removes and returns k's spare.
func (p *sparePool) pop(k spareKey) (spare, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s, ok := p.ready[k]
	delete(p.ready, k)
	return s, ok
}

// popIf removes and returns every spare that drop selects.
func (p *sparePool) popIf(drop func(spareKey, spare) bool) []spare {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []spare
	for k, s := range p.ready {
		if drop(k, s) {
			out = append(out, s)
			delete(p.ready, k)
		}
	}
	return out
}

// reserve claims the build of k's spare, if k has none and the pool has room.
func (p *sparePool) reserve(k spareKey, limit int) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.ready[k]; ok || p.closed || p.building[k] || len(p.ready)+len(p.building) >= limit {
		return false
	}
	p.building[k] = true
	p.wg.Add(1)
	return true
}

// put ends the build that reserve claimed. false: the pool closed meanwhile.
func (p *sparePool) put(k spareKey, s spare) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return false
	}
	p.ready[k] = s
	return true
}

func (m *Manager) dropSpares(drop func(spareKey, spare) bool) int {
	gone := m.spares.popIf(drop)
	for _, s := range gone {
		m.deleteSpare(s.id)
	}
	return len(gone)
}

func anySpare(spareKey, spare) bool { return true }

func (m *Manager) deleteSpare(id string) {
	if _, err := m.Delete(context.Background(), id); err != nil && !errors.Is(err, errNotFound) {
		log.Printf("%s: dropping a spare: %v", id, err)
	}
}

// yieldSpares reports whether err is an admission refusal that dropping spares may have
// lifted: the caller then tries once more. m.mu must not be held.
// ponytail: drops all of them; pick by team and size if refusals become common.
func (m *Manager) yieldSpares(err error) bool {
	var ae *apiErr
	if !errors.As(err, &ae) || (ae.code != http.StatusTooManyRequests && ae.code != http.StatusServiceUnavailable && ae.code != http.StatusInsufficientStorage) {
		return false
	}
	return m.dropSpares(anySpare) > 0
}

// closeSpares stops building and removes every spare: boatd is about to exit.
func (m *Manager) closeSpares() {
	m.spares.mu.Lock()
	m.spares.closed = true
	m.spares.mu.Unlock()
	m.spares.cancel()
	m.spares.wg.Wait()
	m.dropSpares(anySpare)
}

// reapSpares drops the spares nobody took for a while and those of a replaced template.
func (m *Manager) reapSpares() {
	now := m.now()
	m.dropSpares(func(k spareKey, s spare) bool {
		return now.Sub(s.made) > spareMaxIdle || s.stamp != m.warmStamp(k.image)
	})
}

// refillSpare builds the next spare for a create like r in the background.
func (m *Manager) refillSpare(r CreateReq) {
	if m.cfg.WarmSpares <= 0 || r.Snapshot != "" || len(m.cfg.PublicIPv4) > 0 || m.warmTemplate(r.Image, r.Size) == "" {
		return // ponytail: a spare would hold a public address of the pool
	}
	k := spareKey{r.Team, r.Image, r.Size}
	if !m.spares.reserve(k, m.cfg.WarmSpares) {
		return
	}
	go func() {
		defer m.spares.wg.Done()
		defer func() {
			m.spares.mu.Lock()
			delete(m.spares.building, k)
			m.spares.mu.Unlock()
		}()
		if !m.opsIn.waitQuiet(m.spares.ctx, m.spares.delay, spareMaxWait) {
			return
		}
		if err := m.buildSpare(m.spares.ctx, k); err != nil {
			log.Printf("spare for %s %s@%s: %v", k.team, k.image, k.size, err)
		}
	}()
}

func (m *Manager) buildSpare(ctx context.Context, k spareKey) error {
	stamp, warm := m.warmStamp(k.image), m.warmTemplate(k.image, k.size)
	if warm == "" {
		return nil
	}
	p, err := m.prepareCreate(ctx, CreateReq{Team: k.team, Image: k.image, Size: k.size}, warm)
	if err != nil {
		return err
	}
	p.base.Spare, p.base.PendingCopy = true, true
	ctx, end := startOp(ctx, "spare")
	v, err := m.alloc(p.base, Creating)
	if err != nil {
		return err // no room: a spare never makes any
	}
	id := v.ID
	defer func() { end(id, err) }()
	if v, err = m.finishCreate(ctx, v, p, 0); err == nil && !v.AgentReady {
		err = errors.New("the guest agent did not answer")
	}
	if err == nil {
		m.rehearseSpare(ctx, v)
		if !m.spares.put(k, spare{id, stamp, m.now()}) {
			err = context.Canceled
		}
	}
	if err != nil {
		m.deleteSpare(id)
	}
	return err
}

// takeSpare gives the spare that fits p, if any, to the create r. ok is false when there
// is none (left): the create then restores a VM as always.
func (m *Manager) takeSpare(ctx context.Context, r CreateReq, p createPlan) (_ VM, ok bool, err error) {
	s, ok := m.spares.pop(spareKey{r.Team, r.Image, r.Size})
	if !ok {
		return VM{}, false, nil
	}
	ctx, end := m.startOp(context.WithoutCancel(ctx), "create-spare") // it runs already, see bringUp
	defer func() { end(s.id, err) }()
	if err := m.spareFits(ctx, s, p); err != nil {
		log.Printf("%s: spare not used: %v", s.id, err)
		m.deleteSpare(s.id)
		return VM{}, false, nil
	}
	unlock := m.lock(s.id)
	defer unlock()
	t0 := time.Now()
	v, err := m.update(s.id, "created", func(x *VM) { // durable, still without network and identity
		x.Spare, x.PendingCopy, x.AgentReady, x.NeedIdentity = false, false, false, true
		x.Labels, x.TTLS, x.IdleStopS = p.base.Labels, p.base.TTLS, p.base.IdleStopS
		x.CreatedAt = m.now()
		if r.Name != "" {
			x.Name = r.Name
		}
	})
	if err != nil {
		unlock()
		m.deleteSpare(s.id)
		return VM{}, false, nil
	}
	if v, err = m.publishSpare(v); err != nil {
		v, err = m.fail(s.id, err)
		return v, true, err
	}
	stage(ctx, "take", t0)
	if v, err = m.initGuest(ctx, v, r.Env, true, true); err != nil {
		v, err = m.fail(s.id, err)
	}
	return v, true, err
}

// spareFits: the spare is alive, of the current template, and within what the team and
// the host allow (it is already counted there).
func (m *Manager) spareFits(ctx context.Context, s spare, p createPlan) error {
	if s.stamp != m.warmStamp(p.base.Image) {
		return errors.New("its template was replaced")
	}
	m.mu.Lock()
	err := m.quotaLocked(p.base.Team, Size{p.base.VCPU, p.base.MemMiB, p.base.DiskGiB}, s.id)
	m.mu.Unlock()
	if err != nil {
		return err
	}
	if m.cfg.cgroupLimits { // full CPU share again, or it is not used
		if err := os.WriteFile(filepath.Join(cgroupRoot, m.cfg.CgroupParent, s.id, "cpu.weight"), []byte(vmCPUWeight), 0); err != nil {
			return err
		}
	}
	return waitAgent(ctx, filepath.Join(m.root(s.id), vsockUDS), time.Second)
}

// publishSpare makes a taken spare a running VM: from here it is billed and listed.
func (m *Manager) publishSpare(v VM) (VM, error) {
	v, err := m.update(v.ID, "", func(x *VM) {
		x.State, x.SSHPolicyReady = Running, m.cfg.standaloneReady(*x)
		x.ExpiresAt = deadline(m.now(), x.TTLS)
	})
	if err != nil {
		return v, err
	}
	if v.SSHPolicyReady {
		return v, m.syncNet()
	}
	return v, m.syncRoutes()
}

func withoutSpares(vms []VM) []VM {
	return slices.DeleteFunc(vms, func(v VM) bool { return v.Spare })
}
