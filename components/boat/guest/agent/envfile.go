package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// /etc/boat/env is a compatibility symlink. Replace the canonical tmpfs file so an atomic
// write cannot replace that link with a persistent credential file.
var envFile = "/run/boat/env"

func isAlnum(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}

// isToken: lo to hi characters of [A-Za-z0-9_-].
func isToken(s string, lo, hi int) bool {
	for i := range len(s) {
		if !isAlnum(s[i]) && s[i] != '_' && s[i] != '-' {
			return false
		}
	}
	return lo <= len(s) && len(s) <= hi
}

func validEnvKey(k string) bool {
	return isToken(k, 1, len(k)) && !strings.Contains(k, "-") && (k[0] < '0' || k[0] > '9')
}

// shellSplit is shlex.split(s, comments=True): POSIX quoting, no expansion.
func shellSplit(s string) ([]string, error) {
	var out []string
	var word strings.Builder
	in := false // inside a word, possibly an empty quoted one
	flush := func() {
		if in {
			out = append(out, word.String())
		}
		word.Reset()
		in = false
	}
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case ' ', '\t', '\r', '\n':
			flush()
		case '#': // also inside a word, as shlex has it
			flush()
			if n := strings.IndexByte(s[i:], '\n'); n >= 0 {
				i += n
			} else {
				i = len(s)
			}
		case '\\':
			if i++; i == len(s) {
				return nil, &opError{"No escaped character", codeInvalid}
			}
			word.WriteByte(s[i])
			in = true
		case '\'', '"':
			n := quoted(s[i+1:], c, &word)
			if n < 0 {
				return nil, &opError{"No closing quotation", codeInvalid}
			}
			i += n
			in = true
		default:
			word.WriteByte(c)
			in = true
		}
	}
	flush()
	return out, nil
}

// quoted appends the quoted text at the start of s and returns its length with the
// closing quote, or -1 if there is none.
func quoted(s string, quote byte, word *strings.Builder) int {
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == quote:
			return i + 1
		case s[i] == '\\' && quote == '"' && i+1 < len(s):
			i++
			if s[i] != '"' && s[i] != '\\' {
				word.WriteByte('\\')
			}
		}
		word.WriteByte(s[i])
	}
	return -1
}

// shellQuote is shlex.quote.
func shellQuote(s string) string {
	safe := s != ""
	for i := range len(s) {
		safe = safe && (isAlnum(s[i]) || strings.IndexByte("_@%+=:,./-", s[i]) >= 0)
	}
	if safe {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

func readEnvFile(required bool) (map[string]string, error) {
	env := map[string]string{}
	b, err := os.ReadFile(envFile)
	if errors.Is(err, fs.ErrNotExist) && !required {
		return env, nil
	}
	if err != nil {
		return nil, err
	}
	words, err := shellSplit(string(b)) // set_env quotes whole values, newlines included
	if err != nil {
		return nil, err
	}
	for _, w := range words {
		if k, v, ok := strings.Cut(w, "="); ok && validEnvKey(k) {
			env[k] = v
		}
	}
	return env, nil
}

func opGetEnv(_ request, send sendFunc) error {
	env, err := readEnvFile(true)
	if err != nil {
		return err
	}
	return send(object{"ok": true, "vars": env})
}

func opSetEnv(req request, send sendFunc) error {
	vars, ok := req["vars"].(map[string]any)
	if !ok {
		return &opError{"vars must be an object", codeInvalid}
	}
	lines := make([]string, 0, len(vars))
	for k, v := range vars {
		if !validEnvKey(k) {
			return &opError{"bad env key: " + pyRepr(k), codeInvalid}
		}
		lines = append(lines, "export "+k+"="+shellQuote(pyStr(v))+"\n")
	}
	slices.Sort(lines)
	pw, _ := userInfo(execUser) // login shells of the VM user must be able to source it
	if err := replaceFile(envFile, strings.Join(lines, ""), 0o600, pw); err != nil {
		return err
	}
	return send(object{"ok": true, "count": len(lines)})
}

// replaceFile writes a private temporary file, distinct for concurrent calls, and renames
// it over path.
func replaceFile(path, text string, mode os.FileMode, owner *passwd) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".env-")
	if err != nil {
		return err
	}
	defer func() {
		f.Close()
		if err != nil {
			os.Remove(f.Name())
		}
	}()
	if err = f.Chmod(mode); err != nil {
		return err
	}
	if owner != nil {
		if err = f.Chown(int(owner.uid), int(owner.gid)); err != nil {
			return err
		}
	}
	if _, err = f.WriteString(text); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
