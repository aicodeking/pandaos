package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"
)

func FuzzReadLine(f *testing.F) {
	f.Add([]byte("{}\n{\"a\":1}\nrest"))
	f.Add([]byte("\n\n"))
	f.Add(bytes.Repeat([]byte("x"), 100))
	f.Fuzz(func(t *testing.T, in []byte) {
		r := bufio.NewReaderSize(bytes.NewReader(in), 16)
		var got []byte
		for {
			line, err := readLine(r)
			if err != nil {
				break
			}
			if n := bytes.IndexByte(line, '\n'); len(line) == 0 || n >= 0 && n != len(line)-1 {
				t.Fatalf("not one line: %q", line)
			}
			got = append(got, line...)
		}
		if !bytes.Equal(got, in) {
			t.Fatalf("read %q of %q", got, in)
		}
	})
}

func FuzzParseRequest(f *testing.F) {
	for _, s := range []string{`{"op":"health"}`, `[]`, `{"a":1e999}`, `{} {}`, "{\"a\":\"\xff\"}", `{"seen":1.0}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, in []byte) {
		req, err := parseRequest(in)
		if err != nil {
			if errorReply(err)["code"] != codeInvalid {
				t.Fatalf("%q: %v", in, err)
			}
			return
		}
		if !json.Valid(bytes.TrimSpace(in)) {
			t.Fatalf("accepted %q", in)
		}
		for _, v := range req { // the conversions take any JSON value
			pyRepr(v)
			pyFloat(v)
			strictInt(v)
			b64d(v)
		}
	})
}

func FuzzShellQuote(f *testing.F) {
	f.Add("it's \"x\" $y\n#z\\")
	f.Add("")
	f.Fuzz(func(t *testing.T, s string) {
		got, err := shellSplit("export K=" + shellQuote(s) + "\n")
		if err != nil || len(got) != 2 || got[1] != "K="+s {
			t.Fatalf("%q came back as %q, %v", s, got, err)
		}
	})
}

// endless yields one line that never ends.
type endless struct{}

func (endless) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'x'
	}
	return len(p), nil
}
func (endless) Close() error { return nil }

type rw struct {
	io.Reader
	bytes.Buffer
}

func (c *rw) Read(p []byte) (int, error) { return c.Reader.Read(p) }
func (c *rw) Close() error               { return nil }

func TestRequestTooLarge(t *testing.T) {
	c := &rw{Reader: endless{}}
	handleConn(c)
	if want := `{"code":"invalid_argument","error":"request too large"}` + "\n"; c.String() != want {
		t.Fatalf("got %.200q", c.String())
	}
}

func TestReprNumber(t *testing.T) {
	for in, want := range map[string]string{"1": "1", "-0": "0", "1.0": "1.0", "1e3": "1000.0", "1e16": "1e+16",
		"0.00001": "1e-05", "1e999": "inf", "-1e999": "-inf", "0.1": "0.1", "123456789012345678901": "123456789012345678901"} {
		if got := pyRepr(json.Number(in)); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}

func TestReseedGate(t *testing.T) {
	credited := 0
	old := creditEntropy
	creditEntropy = func(b []byte) error { credited += len(b); return nil }
	defer func() { creditEntropy = old }()
	send := func(any) error { return nil }
	if takeReseed(nil) == nil {
		t.Fatal("identity without a reseed")
	}
	key := strings.Repeat("A", 88)
	if err := opReseed(request{"entropy_b64": key, "generation": json.Number("3")}, send); err != nil || credited != 66 {
		t.Fatal(err, credited)
	}
	if takeReseed(json.Number("4")) == nil {
		t.Fatal("wrong generation accepted")
	}
	if err := takeReseed(json.Number("3")); err != nil {
		t.Fatal(err)
	}
	if takeReseed(nil) == nil {
		t.Fatal("one reseed armed two identities")
	}
}

func TestTenantOpsAreHeldUntilBooted(t *testing.T) {
	oldFile, oldTimeout := bootedFile, bootedTimeout
	bootedFile, bootedTimeout = t.TempDir()+"/booted", 0
	booted.Store(false)
	defer func() { bootedFile, bootedTimeout = oldFile, oldTimeout; booted.Store(true) }()
	early := map[string]bool{"health": true, "reseed": true, "set_identity": true, "set_clock": true,
		"set_env": true, "get_env": true, "sync": true, "shutdown": true}
	send := func(any) error { t.Fatal("answered before the guest was up"); return nil }
	for name, op := range ops {
		if op.early != early[name] {
			t.Errorf("%s: early = %v", name, op.early)
		}
		if op.early {
			continue
		}
		err := dispatch([]byte(`{"op":"`+name+`"}`), send)
		if err == nil || !strings.Contains(err.Error(), "still booting") || errorReply(err)["code"] != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := os.WriteFile(bootedFile, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := waitBooted(); err != nil {
		t.Fatal(err)
	}
}

// The one deliberate difference from the Python agent, whose pattern let "A\n" pass.
func TestEnvKeyTakesNoNewline(t *testing.T) {
	for k, want := range map[string]bool{"A": true, "_a1": true, "A\n": false, "": false, "1A": false, "A-B": false} {
		if validEnvKey(k) != want {
			t.Errorf("%q: %v", k, !want)
		}
	}
}
