package main

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

// Memory that a stop saved but could not put in place (pending.go) is the VM's memory: a
// resize, a fork and a snapshot treat it so.

func TestResizeOfAVMWithPendingMemory(t *testing.T) {
	m, h, id, _ := notInstalled(t)
	ctx := context.Background()
	var ae *apiErr
	if _, err := m.Resize(ctx, id, ResizeReq{Size: "large"}); !errors.As(err, &ae) || ae.code != http.StatusConflict {
		t.Fatalf("a new shape for saved memory: %v", err)
	}
	if v, err := m.Resize(ctx, id, ResizeReq{DiskGiB: 3}); err != nil || !v.DiskGrown || !v.SnapPending {
		t.Fatalf("the guest in that memory has to learn of its new disk: %+v %v", v, err)
	}
	v, err := m.Resize(ctx, id, ResizeReq{Size: "large", DiscardMemory: true})
	if err != nil || v.SnapPending || v.HasSnapshot || v.DiskGrown || v.Error != "" || v.MemMiB != 1024 {
		t.Fatalf("%+v %v", v, err)
	}
	for _, f := range []string{snapState, vmstate, memFile} {
		if exists(filepath.Join(m.root(id), f)) {
			t.Errorf("%s is still there", f)
		}
	}
	if v, err := m.Start(ctx, id, nil); err != nil || !v.AgentReady {
		t.Fatalf("%+v %v", v, err)
	}
	if loads, boots := h.loads(id); loads != 0 || boots != 2 {
		t.Fatalf("%d loads, %d boots", loads, boots)
	}
}

// Whatever a crash leaves: no record of a new shape while the old memory is there, and no
// record of memory that is not.
func TestResizeDiscardsMemoryInASafeOrder(t *testing.T) {
	for _, pending := range []bool{true, false} {
		var m *Manager
		var id string
		if pending {
			m, _, id, _ = notInstalled(t)
		} else {
			m, _, id = stoppedVM(t, nil)
		}
		state := map[bool]string{true: snapState, false: vmstate}[pending]
		m.removeFile = func(path string) error {
			if v := onDisk(t, m, id); v.HasSnapshot || v.SnapPending || v.MemMiB != 512 {
				t.Errorf("removing %s under %+v", filepath.Base(path), v)
			}
			if filepath.Base(path) == state {
				return errors.New("unlink: io")
			}
			return nil
		}
		if _, err := m.Resize(context.Background(), id, ResizeReq{Size: "large", DiscardMemory: true}); err == nil || !strings.Contains(err.Error(), "unlink: io") {
			t.Fatalf("resized over memory that is still there: %v", err)
		}
		if v, _ := m.get(id); v.MemMiB != 512 {
			t.Fatalf("%+v", v)
		}
	}
}

func TestForkAndSnapshotTakePendingMemory(t *testing.T) {
	ctx := context.Background()
	for name, start := range map[string]func(*Manager, string) (VM, error){
		"fork": func(m *Manager, id string) (VM, error) { return m.Fork(ctx, id, "", "", nil) },
		"snapshot": func(m *Manager, id string) (VM, error) {
			s, err := m.CreateSnapshot(ctx, id, "s")
			if err != nil {
				return VM{}, err
			}
			return m.Create(ctx, CreateReq{Team: "t", Snapshot: s.ID})
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, h, id, on := notInstalled(t)
			if _, err := start(m, id); err == nil || !strings.Contains(err.Error(), "not put in place") {
				t.Fatalf("it left the saved memory out: %v", err)
			}
			if v, _ := m.get(id); !v.SnapPending || len(m.list("")) != 1 || len(m.Snapshots(id)) != 0 {
				t.Fatalf("%+v, %d VMs", v, len(m.list("")))
			}
			*on = false
			c, err := start(m, id)
			if err != nil || !c.AgentReady {
				t.Fatalf("%+v %v", c, err)
			}
			if loads, boots := h.loads(c.ID); loads != 1 || boots != 0 {
				t.Fatalf("%d loads, %d boots: not from the memory", loads, boots)
			}
			if v, _ := m.get(id); v.SnapPending || !v.HasSnapshot || v.Error != "" || !hasMemory(m, id) {
				t.Fatalf("%+v", v)
			}
			eventually(t, "the memory to be durable", func() bool { return onDisk(t, m, id).SnapSynced })
			if v, err := m.Start(ctx, id, nil); err != nil || !v.AgentReady {
				t.Fatalf("%+v %v", v, err)
			}
			keepsData(t, m, id)
			noLeaks(t, m, h)
		})
	}
}
