package main

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// pagedVM is a VM resumed with a pager.
func pagedVM(t *testing.T) (*Manager, *fakeHost, VM) {
	t.Helper()
	m, h := newTestManager(t, func(c *Config) { c.UffdRestore = true })
	v := mustCreate(t, m, CreateReq{Team: "t"})
	return m, h, resumed(t, m, v.ID)
}

func resumed(t *testing.T, m *Manager, id string) VM {
	t.Helper()
	if _, err := m.Stop(context.Background(), id, ""); err != nil {
		t.Fatal(err)
	}
	saveWS(m.vmDir(id), []pageRange{{0, 4096}}, nil)
	v, err := m.Start(context.Background(), id, nil)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestPagedRestoreAndFallback(t *testing.T) {
	m, h, v := pagedVM(t)
	if !h.fcOf(t, m, v.ID).called("backend Uffd") || m.pagerOf(v.ID) == 0 {
		t.Fatal("the restore did not use its pager")
	}
	h.failPager = true
	v = resumed(t, m, v.ID)
	if !h.fcOf(t, m, v.ID).called("backend File") || m.pagerOf(v.ID) != 0 {
		t.Fatal("a restore without a pager must map the memory file")
	}
	h.failPager, m.cfg.UffdRestore = false, false
	v = resumed(t, m, v.ID)
	if !h.fcOf(t, m, v.ID).called("backend File") || h.pagerOf(v.PID) != 0 {
		t.Fatal("a pager without uffdRestore")
	}
}

func TestPagerAndVMMEndTogether(t *testing.T) {
	m, h, v := pagedVM(t)
	pager := m.pagerOf(v.ID)
	h.Kill(pager)
	eventually(t, "a VM without its pager to be stopped", func() bool { x, _ := m.get(v.ID); return x.State == Stopped })
	if h.Alive(v.PID, v.ID) {
		t.Fatal("the VMM hangs without its pager")
	}
	v, err := m.Start(context.Background(), v.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	v = resumed(t, m, v.ID)
	pager = m.pagerOf(v.ID)
	if _, err := m.Stop(context.Background(), v.ID, ""); err != nil {
		t.Fatal(err)
	}
	if h.Alive(pager, v.ID) || m.pagerOf(v.ID) != 0 {
		t.Fatal("the pager outlived its VM")
	}
}

func TestPagerAcrossBoatdRestart(t *testing.T) {
	for _, diesMeanwhile := range []bool{false, true} {
		m, h, v := pagedVM(t)
		m.closeWatches()
		pager := m.pagerOf(v.ID)
		if diesMeanwhile {
			h.Kill(pager)
		}
		m2, err := newManager(m.cfg, h.run, h)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(m2.closeWatches)
		x, _ := m2.get(v.ID)
		if diesMeanwhile {
			if x.State != Stopped || h.Alive(v.PID, v.ID) {
				t.Fatalf("a VM without a pager was adopted: %+v", x)
			}
			continue
		}
		if x.State != Running || x.PID != v.PID {
			t.Fatalf("not adopted: %+v", x)
		}
		h.Kill(pager)
		eventually(t, "the adopted VM to stop with its pager", func() bool { x, _ := m2.get(v.ID); return x.State == Stopped })
	}
}

func TestUffdRestoreConfig(t *testing.T) {
	c := defaultConfig()
	c.UffdRestore = true
	if err := c.validate(); err != nil {
		t.Fatal(err)
	}
	c.UntrustedTenants = true
	if c.validate() == nil {
		t.Fatal("uffdRestore accepted with untrustedTenants")
	}
}

func TestPagerFaultsJoinTheWorkingSet(t *testing.T) {
	m, _, v := pagedVM(t)
	var b []byte
	for _, off := range []uint64{8 << 20, 5 << 20} {
		b = binary.NativeEndian.AppendUint64(b, off)
	}
	if err := os.WriteFile(filepath.Join(m.vmDir(v.ID), pagerLog), append(b, 1, 2), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Stop(context.Background(), v.ID, ""); err != nil {
		t.Fatal(err)
	}
	want := []pageRange{{0, wsPage}, {8 << 20, wsPage}, {5 << 20, wsPage}}
	if got := readWS(m.vmDir(v.ID)).Need; !reflect.DeepEqual(got, want) {
		t.Fatalf("working set %v, want %v", got, want)
	}
}
