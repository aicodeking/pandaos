package main

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
)

// The image resolves users from files only, so these read them as the libc would.
var passwdFile, groupFile = "/etc/passwd", "/etc/group"

type passwd struct {
	name, home, shell string
	uid, gid          uint32
}

func parseID(s string) (uint32, bool) {
	n, err := strconv.ParseUint(s, 10, 32)
	return uint32(n), err == nil
}

func findUser(match func(*passwd) bool) (*passwd, error) {
	b, err := os.ReadFile(passwdFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Split(line, ":")
		if len(f) != 7 || line[0] == '#' {
			continue
		}
		uid, ok1 := parseID(f[2])
		gid, ok2 := parseID(f[3])
		if p := (&passwd{f[0], f[5], f[6], uid, gid}); ok1 && ok2 && f[0] != "" && match(p) {
			return p, nil
		}
	}
	return nil, nil
}

// groups is getgrouplist(name, gid).
func (p *passwd) groups() ([]uint32, error) {
	b, err := os.ReadFile(groupFile)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	out := []uint32{p.gid}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Split(line, ":")
		if len(f) != 4 {
			continue
		}
		if gid, ok := parseID(f[2]); ok && !slices.Contains(out, gid) && slices.Contains(strings.Split(f[3], ","), p.name) {
			out = append(out, gid)
		}
	}
	return out, nil
}

// userInfo is the user to switch to, or nil to run as ourselves (no name, or not root).
func userInfo(name any) (*passwd, error) {
	if os.Geteuid() != 0 || !truthy(name) {
		return nil, nil
	}
	s, ok := name.(string)
	if !ok {
		return nil, &opError{"getpwnam() argument must be str, not " + pyType(name), codeInvalid}
	}
	p, err := findUser(func(p *passwd) bool { return p.name == s })
	if err == nil && p == nil {
		err = &opError{"no such user: " + s, "invalid_user"}
	}
	return p, err
}
