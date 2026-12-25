package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// The first agent was Python, and callers send values that only Python's conversions
// define ("timeout_s": "5", an env value of true). These keep its rules and its texts.

func pyRepr(v any) string {
	switch x := v.(type) {
	case nil:
		return "None"
	case bool:
		if x {
			return "True"
		}
		return "False"
	case string:
		return reprString(x)
	case json.Number:
		return reprNumber(x)
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = pyRepr(e)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]any:
		parts := make([]string, 0, len(x))
		for k, e := range x {
			parts = append(parts, reprString(k)+": "+pyRepr(e))
		}
		sort.Strings(parts) // Python keeps the request's order, which a Go map has lost
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return fmt.Sprint(v)
}

// pyStr is str(v).
func pyStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return pyRepr(v)
}

func reprString(s string) string {
	quote := byte('\'')
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		quote = '"'
	}
	var b strings.Builder
	b.WriteByte(quote)
	for _, r := range s {
		switch {
		case r == rune(quote) || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == ' ' || unicode.IsPrint(r):
			b.WriteRune(r)
		case r < 0x100:
			fmt.Fprintf(&b, `\x%02x`, r)
		case r < 0x10000:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			fmt.Fprintf(&b, `\U%08x`, r)
		}
	}
	b.WriteByte(quote)
	return b.String()
}

func isInt(n json.Number) bool { return !strings.ContainsAny(string(n), ".eE") }

func reprNumber(n json.Number) string {
	if isInt(n) {
		if i, ok := new(big.Int).SetString(string(n), 10); ok {
			return i.String()
		}
		return string(n)
	}
	f, _ := n.Float64() // out of range: ±Inf, as in Python
	if math.IsInf(f, 0) {
		return strings.ToLower(strings.TrimPrefix(strconv.FormatFloat(f, 'g', -1, 64), "+"))
	}
	if a := math.Abs(f); a != 0 && (a < 1e-4 || a >= 1e16) {
		return strconv.FormatFloat(f, 'e', -1, 64)
	}
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

func pyType(v any) string {
	switch x := v.(type) {
	case nil:
		return "NoneType"
	case bool:
		return "bool"
	case string:
		return "str"
	case json.Number:
		if isInt(x) {
			return "int"
		}
		return "float"
	case []any:
		return "list"
	}
	return "dict"
}

// truthy is bool(v).
func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case json.Number:
		f, err := x.Float64()
		return err != nil || f != 0
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	}
	return true
}

// pyFloat is float(v).
func pyFloat(v any) (float64, error) {
	switch x := v.(type) {
	case bool:
		if x {
			return 1, nil
		}
		return 0, nil
	case json.Number:
		f, _ := x.Float64()
		return f, nil
	case string:
		s := strings.TrimSpace(x)
		if f, err := strconv.ParseFloat(s, 64); (err == nil || math.IsInf(f, 0)) && !strings.ContainsAny(s, "xXpP") {
			return f, nil
		}
		return 0, &opError{"could not convert string to float: " + pyRepr(x), codeInvalid}
	}
	return 0, &opError{"float() argument must be a string or a real number, not '" + pyType(v) + "'", codeInvalid}
}

// strictInt is an int that is not a bool and not a float.
func strictInt(v any) (int64, bool) {
	n, ok := v.(json.Number)
	if !ok || !isInt(n) {
		return 0, false
	}
	i, err := n.Int64()
	return i, err == nil
}

// seconds turns a caller's float into a Duration that cannot overflow.
func seconds(f float64) time.Duration {
	const limit = float64(100 * 365 * 24 * 3600)
	if math.IsNaN(f) {
		return 0
	}
	return time.Duration(math.Max(-limit, math.Min(limit, f)) * float64(time.Second))
}

// b64d decodes strictly: no newlines, full padding. A missing value is empty.
func b64d(v any) ([]byte, error) {
	if !truthy(v) {
		return nil, nil
	}
	s, ok := v.(string)
	if !ok {
		return nil, &opError{"bad base64: not a string", codeInvalid}
	}
	if strings.ContainsAny(s, "\r\n") { // the decoder would skip them
		return nil, &opError{"bad base64: Only base64 data is allowed", codeInvalid}
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, &opError{"bad base64: " + err.Error(), codeInvalid}
	}
	return b, nil
}
