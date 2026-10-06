package redact

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

var (
	leakedBearer = regexp.MustCompile(`(?i)\bbearer\s+[^\s*"'\\]`)
	leakedJWT    = regexp.MustCompile(`eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*`)
)

// Test_NoLeak fails t when captured output still holds a secret. out is a
// string, []byte or fmt.Stringer (for example *bytes.Buffer). It checks every
// value in secrets plus the shapes String masks: Bearer tokens, JWTs and
// Luhn-valid card numbers. Other packages call it in their leak tests.
func Test_NoLeak(t testing.TB, out any, secrets ...string) {
	t.Helper()
	var text string
	switch v := out.(type) {
	case string:
		text = v
	case []byte:
		text = string(v)
	case fmt.Stringer:
		text = v.String()
	default:
		t.Fatalf("redact.Test_NoLeak: unsupported output type %T", out)
		return
	}
	for _, s := range secrets {
		if s != "" && strings.Contains(text, s) {
			t.Errorf("output leaks a registered secret (%d bytes)", len(s))
		}
	}
	if leakedBearer.MatchString(text) {
		t.Errorf("output leaks a Bearer token: %s", leakedBearer.FindString(text))
	}
	if leakedJWT.MatchString(text) {
		t.Errorf("output leaks a JWT")
	}
	if masked := maskPAN(text); masked != text {
		t.Errorf("output leaks a card number")
	}
}
