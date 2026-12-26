package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// What a restore's retry rests on (resume.go), with the kernel's own tap: a new one has
// counted nothing, opening it counts nothing, one frame counts, and the count outlives the
// process that sent it.
func TestTapFramesOfARealTap(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root")
	}
	v := VM{ID: "vm-a", Index: 64999}
	ns := netnsFor(v.Index)
	sh := func(script string) {
		t.Helper()
		if out, err := exec.Command("sh", "-ec", script).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", script, err, out)
		}
	}
	t.Cleanup(func() { exec.Command("ip", "netns", "del", ns).Run() })
	sh("ip netns add " + ns + "; ip -n " + ns + " tuntap add dev " + guestTap + " mode tap; ip -n " + ns + " link set " + guestTap + " up")
	const open = `import fcntl, os, struct, sys
fd = os.open("/dev/net/tun", os.O_RDWR)
fcntl.ioctl(fd, 0x400454ca, struct.pack("16sH", b"tap0", 0x0002 | 0x1000))
for _ in range(int(sys.argv[1])): os.write(fd, b"\xff" * 6 + b"\x06" + b"\0" * 5 + b"\x08\x06" + b"\0" * 46)
os.kill(os.getpid(), 9)`
	for i, want := range []uint64{0, 0, 1, 3} { // cumulative: untouched, opened, one frame, two more
		if i > 0 {
			frames := []string{"0", "1", "2"}[i-1]
			cmd := exec.Command("ip", "netns", "exec", ns, "python3", "-c", open, frames)
			if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(err.Error(), "killed") {
				t.Fatalf("writer: %v %s", err, out)
			}
		}
		if n, err := (realProcs{}).TapFrames(v); err != nil || n != want {
			t.Fatalf("step %d: %d frames, want %d (%v)", i, n, want, err)
		}
	}
	exec.Command("ip", "netns", "del", ns).Run()
	if _, err := (realProcs{}).TapFrames(v); err == nil {
		t.Fatal("no netns must be an error, not zero frames")
	}
}
