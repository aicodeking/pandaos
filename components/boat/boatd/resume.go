package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// ---- a restore that dies before its guest answered ----
//
// Firecracker can end right after it loaded a snapshot (KVM_EXIT_FAIL_ENTRY on nested
// KVM, a pager that dies, the OOM killer). vmstate therefore stays until the guest agent
// has answered, and the load is tried once more if, and only if, the dead run provably did
// nothing that anyone could have seen. All of this has to hold once its VMM is gone:
//
//   - no answer: nobody, boatd's own health check included, ever completed a connection to
//     the guest's agent. That is the guest's only way to talk to the host: no request is
//     sent before it, and nothing listens for connections the guest would open.
//   - no traffic: the tap of the VM's own new netns has counted no frame from the VMM.
//   - no disk write: rootfs.ext4 still has the mtime that boatd gave it before the VMM
//     started. The kernel moves it with every write, and boatd itself writes nothing there.
//
// The rest of such a run died with the VMM's memory. If one of them does not hold, or
// cannot be read, that memory is never loaded again: it is set aside in the VM's dir, and
// the VM's next start boots from its disk. It stays there until the next memory save, a
// fresh_boot or the VM's deletion.
//
// loadMark is written before each load and names the vmstate it is about, so a boatd that
// is killed in between knows that this memory may have run. It cannot know what the guest
// did meanwhile, so it never loads it again either. If the mark cannot be written (a full
// disk), vmstate is renamed to stateLoading and loaded from there, which takes no space. If
// that fails too, nothing is loaded. So a vmstate without a mark has never run.

const (
	stateLoading = "vmstate.loading" // in the VM's root: a vmstate that could not be marked, and was told to a VMM
	loadMark     = "loaded"          // in the VM's dir: the vmstate that a VMM was told to load
	keptDir      = "kept"            // in the VM's dir: memory that must not run again
	hostBoot     = "host-boot"       // in stateDir: the host's boot id when boatd last started
	dieWait      = time.Second       // for the VMM of a failed restore to exit on its own
	loadTries    = 2
)

// untouched is the mtime of the disk of a VM being restored.
var untouched = syscall.NsecToTimeval(time.Unix(1, 0).UnixNano())

// trial is one restore whose guest has not answered yet.
type trial struct {
	heard atomic.Bool     // somebody completed a connection to the guest agent
	moved bool            // vmstate is stateLoading: it could not be marked
	sent  bool            // the VMM was told to load
	file  bool            // load from the memory file, without a pager
	paged bool            // the load went through a pager
	over  bool            // the guest answered, or lives on without an agent
	done  <-chan struct{} // of its VMM; nil: none started
	mark  chan error      // loadMark is written
}

// trials by agent socket: dialAgentHS knows no more of a VM than that.
var trials sync.Map

func agentHeard(sock string) {
	if t, ok := trials.Load(sock); ok {
		t.(*trial).heard.Store(true)
	}
}

func (m *Manager) agentSock(id string) string { return filepath.Join(m.root(id), vsockUDS) }

// newTrial prepares the restore of v. The mark is written while the VMM starts.
func (m *Manager) newTrial(v VM) *trial {
	t := &trial{mark: make(chan error, 1)}
	if err := markUntouched(filepath.Join(m.root(v.ID), diskFile)); err != nil {
		log.Printf("%s: disk mtime: %v (a restore that dies is not tried again)", v.ID, err)
	}
	trials.Store(m.agentSock(v.ID), t)
	// A stopped VM's record names a synced snapshot, which a host crash could bring back
	// together with that record: only a durable mark tells that it has run since.
	durable := !v.NeedIdentity || v.State == Starting
	go func() {
		t.mark <- m.writeLoadMark(v.ID, durable)
		close(t.mark)
	}()
	return t
}

func markUntouched(disk string) error {
	f, err := openJail(disk, os.O_RDONLY)
	if err != nil {
		return err
	}
	defer f.Close()
	return syscall.Futimes(int(f.Fd()), []syscall.Timeval{untouched, untouched})
}

// stateKey names one vmstate file: a later one has another inode or mtime.
func (m *Manager) stateKey(id string) (string, error) {
	f, err := openJail(filepath.Join(m.root(id), vmstate), os.O_RDONLY)
	if err != nil {
		return "", err
	}
	defer f.Close()
	k, _, err := fileKey(f)
	if err != nil {
		return "", err
	}
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d %d\n", k.ino, st.ModTime().UnixNano()), nil
}

func (m *Manager) writeLoadMark(id string, durable bool) error {
	key, err := m.stateKey(id)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(m.vmDir(id), loadMark), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(key)
	if err == nil && durable {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

// mayHaveRun: a VMM was told to load the vmstate that is there now.
func (m *Manager) mayHaveRun(id string) bool {
	b, err := os.ReadFile(filepath.Join(m.vmDir(id), loadMark))
	if err != nil {
		return !os.IsNotExist(err) // there is a mark, but what it names is unknown
	}
	key, err := m.stateKey(id)
	if err != nil {
		return !os.IsNotExist(err)
	}
	return string(b) == key || !bytes.HasSuffix(b, []byte("\n")) // torn: assume so
}

// load has the VMM load v's memory and resume it.
func (m *Manager) load(ctx context.Context, v VM, t *trial, fc *fcClient, paged bool) error {
	t0 := time.Now()
	merr := <-t.mark
	stage(ctx, "mark", t0)
	state := vmstate
	if merr != nil { // a full disk must not keep a VM from starting
		log.Printf("%s: load mark: %v (loading from %s)", v.ID, merr, stateLoading)
		if err := m.moveState(v.ID, vmstate, stateLoading); err != nil {
			return fmt.Errorf("its state can be neither marked as loaded nor moved: %w", errors.Join(merr, err))
		}
		state, t.moved = stateLoading, true
		stage(ctx, "unmarked", t0)
	}
	t.sent = true
	return fc.restore(ctx, state, m.cfg.DiffSnapshots, paged)
}

func (m *Manager) moveState(id, from, to string) error {
	rename := m.rename
	if rename == nil {
		rename = os.Rename
	}
	return rename(filepath.Join(m.root(id), from), filepath.Join(m.root(id), to))
}

// endTrial drops vmstate: the guest runs on from it. mem stays: it backs the guest
// (MAP_PRIVATE) and is the next diff's base.
func (m *Manager) endTrial(id string, t *trial) {
	t.over = true
	trials.Delete(m.agentSock(id))
	for _, f := range []string{vmstate, stateLoading} {
		if err := os.Remove(filepath.Join(m.root(id), f)); err != nil && !os.IsNotExist(err) {
			log.Printf("%s: drop %s: %v", id, f, err) // still marked as loaded, or never loaded by that name
		}
	}
}

// resumeErr: a restore failed before its guest answered. intact: the memory is where it
// was and may be loaded by a later start.
type resumeErr struct {
	intact bool
	err    error
	died   bool // its VMM ended on its own
	diskOK bool // the failed run wrote nothing to the disk, and the host did not go down
	gone   bool // the memory could be neither set aside nor left there safely
}

func (e *resumeErr) Error() string {
	if e.intact {
		return fmt.Sprintf("resume failed before the guest answered; its saved memory is intact, start the VM again to retry: %v", e.err)
	}
	return fmt.Sprintf("resume failed before the guest agent answered, and its saved memory may already have run, so it is not loaded again. "+
		"%s%s; the next start boots from the disk: %v",
		map[bool]string{true: "Programs that were running are lost; files on the disk are intact. ", false: "Programs that were running are lost. "}[e.diskOK],
		map[bool]string{true: "The memory could not be kept and was removed", false: "The memory is kept on the host until the VM's next memory save, fresh boot or deletion"}[e.gone], e.err)
}

func (e *resumeErr) Unwrap() error { return e.err }

// bringUp boots or restores v and does a guest's first steps. The caller holds v's lock.
//
// A restore that failed without a trace is tried once more, from the memory file: after a
// paged one the pager may be what failed (a refusal included: Firecracker could not reach
// it), and a file load has nothing else to change. A refused file load is returned as it is.
//
// It does not stop when the client goes away: the guest may run already, and a VMM killed
// then costs it its memory. Every wait for Firecracker or the guest has its own limit. Only what boatd builds for
// itself, a spare or a template, ends with ctx.
func (m *Manager) bringUp(ctx context.Context, v VM, env map[string]string, restore, syncNet bool) (VM, error) {
	if !v.Spare && v.Team != warmTeam {
		ctx = context.WithoutCancel(ctx)
	}
	for try := 1; ; try++ {
		var t *trial
		if restore {
			t = m.newTrial(v)
			t.file = try > 1
		}
		nv, err := m.bootAndPublish(ctx, v, t, syncNet)
		if err == nil {
			nv, err = m.initGuest(ctx, nv, env, v.NeedIdentity, restore)
		}
		if err == nil || t == nil || t.over {
			return nv, err
		}
		died, trace := m.endFailed(v, t)
		if trace != nil {
			m.setAside(v.ID) // if it fails, the load mark stays: see putAside
			return nv, &resumeErr{died: died, err: fmt.Errorf("%w (%w)", err, trace), diskOK: !errors.Is(trace, errDiskTouched), gone: m.memoryGone(v.ID)}
		}
		var refused *fcRefused
		isRefused := errors.As(err, &refused)
		if !(died || isRefused && t.paged) || try == loadTries || ctx.Err() != nil {
			if isRefused && !t.paged {
				return nv, err // the VMM said no to the file: another try gets the same answer
			}
			return nv, &resumeErr{intact: true, died: died, err: err}
		}
		log.Printf("%s: the VMM failed before its guest answered or did anything (paged: %t), loading once more from the file: %v", v.ID, t.paged, err)
	}
}

// endFailed ends what is left of a failed restore. died: its VMM exited on its own.
// trace: why its memory must not be loaded again; nil: the guest provably did nothing.
func (m *Manager) endFailed(v VM, t *trial) (died bool, trace error) {
	if t.done != nil {
		select {
		case <-t.done:
			died = true
		case <-time.After(dieWait):
		}
	}
	now, _ := m.get(v.ID)
	m.killWait(v.ID, now.PID)
	if t.sent {
		trace = m.traces(now, t)
	}
	trials.Delete(m.agentSock(v.ID))
	delVMNet(m.run, v)
	if !t.sent {
		<-t.mark // else load has: nothing writes the mark any more
	}
	if trace == nil {
		if err := os.Remove(filepath.Join(m.vmDir(v.ID), loadMark)); err != nil && !os.IsNotExist(err) {
			log.Printf("%s: %v", v.ID, err)
		}
		if t.moved {
			if err := m.moveState(v.ID, stateLoading, vmstate); err != nil {
				trace = fmt.Errorf("its state could not be put back: %w", err)
			}
		}
	}
	return died, trace
}

// errDiskTouched: the disk may hold writes of the dead run that its guest never finished.
var errDiskTouched = errors.New("the guest had written to its disk, or may have")

// traces looks for anything the dead run of v's guest left outside its VMM.
func (m *Manager) traces(v VM, t *trial) error {
	if v.PID > 0 && m.procs.Alive(v.PID, v.ID) {
		return fmt.Errorf("%w: its VMM does not exit", errDiskTouched)
	}
	f, err := openJail(filepath.Join(m.root(v.ID), diskFile), os.O_RDONLY)
	if err != nil {
		return fmt.Errorf("%w: it cannot be checked: %w", errDiskTouched, err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return fmt.Errorf("%w: it cannot be checked: %w", errDiskTouched, err)
	}
	if st.ModTime().UnixNano() != untouched.Nano() {
		return errDiskTouched
	}
	if t.heard.Load() {
		return errors.New("the guest had accepted a connection")
	}
	switch n, err := m.procs.TapFrames(v); {
	case err != nil:
		return fmt.Errorf("its network traffic cannot be checked: %w", err)
	case n > 0:
		return errors.New("the guest had sent network traffic")
	}
	return nil
}

// TapFrames counts the frames that v's VMM wrote to its tap since the netns was made. The
// tap is persistent: it outlives the VMM.
func (realProcs) TapFrames(v VM) (uint64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ip", "-n", netnsFor(v.Index), "-s", "-j", "link", "show", "dev", guestTap).Output()
	if err != nil {
		return 0, err
	}
	return parseTapFrames(out)
}

func parseTapFrames(out []byte) (uint64, error) {
	var links []struct {
		Name  string `json:"ifname"`
		Stats *struct {
			Rx *struct {
				Packets *uint64 `json:"packets"`
				Errors  uint64  `json:"errors"`
				Dropped uint64  `json:"dropped"`
			} `json:"rx"`
		} `json:"stats64"`
	}
	if err := json.Unmarshal(out, &links); err != nil {
		return 0, err
	}
	if len(links) != 1 || links[0].Name != guestTap || links[0].Stats == nil || links[0].Stats.Rx == nil || links[0].Stats.Rx.Packets == nil {
		return 0, fmt.Errorf("no counters of %s in %.200q", guestTap, out)
	}
	rx := links[0].Stats.Rx
	return *rx.Packets + rx.Errors + rx.Dropped, nil
}

// setAside moves memory that may have run out of the way of every later restore, fork and
// snapshot. false: there is none.
func (m *Manager) setAside(id string) bool {
	ok, _ := m.putAside(id)
	return ok
}

// putAside is setAside with its error. If the move fails, the pair is put back together in
// the VM's root and the load mark names it: no start loads it then (mayHaveRun), and a start
// that cannot set it aside fails rather than cold boot, which would delete it. A state that
// could not be marked (stateLoading) is removed instead: there is nothing else to tell it by.
func (m *Manager) putAside(id string) (bool, error) {
	root, kept := m.root(id), filepath.Join(m.vmDir(id), keptDir)
	state := vmstate
	if !exists(filepath.Join(root, state)) {
		state = stateLoading
	}
	if !exists(filepath.Join(root, state)) || !exists(filepath.Join(root, memFile)) {
		return false, nil
	}
	rename := m.rename
	if rename == nil {
		rename = os.Rename
	}
	err := os.RemoveAll(kept)
	if err == nil {
		err = os.Mkdir(kept, 0o700)
	}
	if err == nil { // vmstate first: the pair is only a snapshot while both exist
		err = rename(filepath.Join(root, state), filepath.Join(kept, vmstate))
		if err == nil {
			if err = rename(filepath.Join(root, memFile), filepath.Join(kept, memFile)); err != nil {
				err = errors.Join(err, rename(filepath.Join(kept, vmstate), filepath.Join(root, state)))
			}
		}
	}
	switch {
	case err == nil:
		log.Printf("%s: this memory is not loaded again: kept in %s", id, kept)
		return true, nil
	case state == stateLoading:
		log.Printf("%s: set memory aside: %v (it is removed: it could not be marked as loaded either)", id, err)
		return true, errors.Join(fmt.Errorf("setting its memory aside: %w", err), os.Remove(filepath.Join(root, state)))
	case !m.mayHaveRun(id):
		err = errors.Join(err, m.writeLoadMark(id, true))
	}
	log.Printf("%s: set memory aside: %v (it stays in place)", id, err)
	return true, fmt.Errorf("setting its memory aside: %w", err)
}

// memoryGone: memory that was to be set aside is neither there nor in its place.
func (m *Manager) memoryGone(id string) bool {
	return !exists(filepath.Join(m.vmDir(id), keptDir, vmstate)) && !exists(filepath.Join(m.root(id), vmstate))
}

// dropKept forgets memory that was set aside.
func (m *Manager) dropKept(id string) error { return os.RemoveAll(filepath.Join(m.vmDir(id), keptDir)) }

// mayHaveRunText is the error of a VM whose memory was set aside after boatd or the host went down.
func (m *Manager) mayHaveRunText(id string) string {
	return (&resumeErr{err: errors.New("boatd or the host went down meanwhile"), gone: m.memoryGone(id)}).Error()
}

// settleAdopted ends the trial of a live VM whose boatd died before its guest answered.
// The caller holds v's lock.
func (m *Manager) settleAdopted(v VM, done <-chan struct{}) {
	if !exists(filepath.Join(m.root(v.ID), vmstate)) && !exists(filepath.Join(m.root(v.ID), stateLoading)) {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-done:
			cancel()
		case <-ctx.Done():
		}
	}()
	err := waitAgent(ctx, m.agentSock(v.ID), time.Duration(m.cfg.BootTimeoutS)*time.Second)
	select {
	case <-done:
		if err != nil {
			return // watch sets it aside
		}
	default:
	}
	m.endTrial(v.ID, &trial{})
}

func bootID() []byte {
	b, _ := os.ReadFile("/proc/sys/kernel/random/boot_id") // none on macOS: tests
	return b
}

// hostRebooted: the host went down since boatd last reconciled here, so files that were
// not synced may be from any time before that.
func (m *Manager) hostRebooted() bool {
	last, err := os.ReadFile(filepath.Join(m.cfg.StateDir, hostBoot))
	return err != nil || !bytes.Equal(bootID(), last)
}

func (m *Manager) noteHostBoot() {
	if !m.hostRebooted() {
		return
	}
	// Never in place: a full disk would leave it empty, and good memory would be dropped.
	if err := writeFileAtomic(filepath.Join(m.cfg.StateDir, hostBoot), bootID(), 0o600); err != nil {
		log.Printf("%s: %v (the next start takes the host for rebooted)", hostBoot, err)
	}
}

// failUp records that v did not come up. A stopped VM is stopped again; a new one failed.
func (m *Manager) failUp(id string, err error, state State, syncNet bool) (VM, error) {
	var re *resumeErr
	if !errors.As(err, &re) {
		return m.failSync(id, err, syncNet)
	}
	_, ferr := m.failSync(id, err, syncNet)
	_, uerr := m.update(id, "", func(x *VM) {
		x.State, x.HasSnapshot, x.AgentReady, x.ExpiresAt = state, re.intact, false, nil
	})
	if re.intact {
		m.startSyncSnapshot(id)
	}
	return VM{}, errors.Join(ferr, uerr)
}

// bootNew starts a freshly materialized VM. It gives the guest its identity if v needs one
// (need_identity): every new VM, copy and spare does.
func (m *Manager) bootNew(ctx context.Context, v VM, restore bool, env map[string]string) (VM, error) {
	return m.bootNewSync(ctx, v, restore, env, true)
}

func (m *Manager) bootNewSync(ctx context.Context, v VM, restore bool, env map[string]string, syncNet bool) (VM, error) {
	defer m.bootIO()()
	nv, err := m.bringUp(ctx, v, env, restore, syncNet)
	if err != nil {
		return m.failUp(v.ID, err, Error, syncNet)
	}
	return nv, nil
}

func (m *Manager) bootAndPublish(ctx context.Context, v VM, t *trial, syncNet bool) (VM, error) {
	t0 := time.Now()
	v, err := m.bootWithSync(ctx, v, t, syncNet)
	if err != nil {
		return v, err
	}
	t1 := time.Now()
	if syncNet {
		if v.SSHPolicyReady {
			err = m.syncNet()
		} else {
			err = m.syncRoutes()
		}
	}
	stage(ctx, "publish", t1)
	log.Printf("%s: boot=%dms net=%dms", v.ID, t1.Sub(t0).Milliseconds(), time.Since(t1).Milliseconds())
	return v, err
}

const guestInitFactor = 2 // whole guest init, in units of bootTimeoutS

// initGuest waits for the agent, then (new VMs) sets identity, (restores)
// fixes the clock, and pushes env. An image without an agent still runs:
// agent_ready stays false. It fails if a restore's VMM ended before the agent answered, and
// if a copy's agent answered but did not take the copy's identity.
func (m *Manager) initGuest(ctx context.Context, v VM, env map[string]string, identity, restored bool) (VM, error) {
	// The guest is untrusted and may answer health, then hang on the next op.
	ctx, cancel := context.WithTimeout(ctx, guestInitFactor*time.Duration(m.cfg.BootTimeoutS)*time.Second)
	defer cancel()
	m.mu.Lock()
	done := m.dones[v.ID]
	m.mu.Unlock()
	go func() { // a dead VMM's guest never answers: do not wait out the boot timeout
		select {
		case <-done:
			cancel()
		case <-ctx.Done():
		}
	}()
	sock := m.agentSock(v.ID)
	t0 := time.Now()
	err := waitAgent(ctx, sock, time.Duration(m.cfg.BootTimeoutS)*time.Second)
	if t, ok := trials.Load(sock); ok {
		if err != nil && isClosed(done) {
			return v, fmt.Errorf("firecracker ended right after the load (see firecracker.log): %w", err)
		}
		m.endTrial(v.ID, t.(*trial))
	}
	t1 := stage(ctx, "agent", t0)
	answered := err == nil
	if err == nil && identity {
		m.reseed(ctx, v, sock)
		stage(ctx, "reseed", t1)
	}
	if err == nil && identity {
		_, err = agentCall(ctx, sock, m.identityReq(v))
	}
	identified := err == nil && identity
	if copied := restored || v.ParentID != "" || v.FromSnapshot != ""; copied && identity && answered && !identified {
		return v, fmt.Errorf("the copy did not get an identity of its own, so it does not run on with its source's: %w", err)
	}
	t2 := stage(ctx, "identity", t1) // reseed included
	if err == nil && restored {
		m.syncClock(ctx, sock)
		if v.DiskGrown {
			if gerr := m.growGuestDisk(ctx, v); gerr != nil {
				log.Printf("%s: grow disk after restore: %v", v.ID, gerr)
			} else {
				v, _ = m.update(v.ID, "", func(x *VM) { x.DiskGrown = false })
			}
		}
	}
	if err == nil && len(env) > 0 {
		_, err = agentCall(ctx, sock, map[string]any{"op": "set_env", "vars": env})
	}
	stage(ctx, "clock_env", t2)
	log.Printf("%s: guest init agent=%dms identity=%dms clock+env=%dms", v.ID, t1.Sub(t0).Milliseconds(), t2.Sub(t1).Milliseconds(), time.Since(t2).Milliseconds())
	msg := ""
	if err != nil {
		msg = err.Error()
		log.Printf("%s: %v", v.ID, err)
	}
	return m.update(v.ID, "", func(x *VM) {
		x.AgentReady, x.Error = err == nil, msg
		x.NeedIdentity = x.NeedIdentity && !identified
	})
}

func isClosed(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}
