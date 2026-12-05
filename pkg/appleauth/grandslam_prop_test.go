package appleauth

import (
	"strings"
	"testing"
	"testing/quick"
	"unicode/utf8"
)

// Property test for commit d83ec3a + UTF-8 truncation invariant.
func TestFormatGrandSlamHTTPErrorProperty(t *testing.T) {
	// Explicit counterexample: 3-byte UTF-8 rune straddling byte 200.
	counterexample := []byte(strings.Repeat("a", 199) + "中" + strings.Repeat("b", 20))
	err := formatGrandSlamHTTPError(500, counterexample, false)
	if !utf8.ValidString(err.Error()) {
		t.Fatalf("invalid UTF-8 in error message: %q", err.Error())
	}

	prop := func(status uint16, body []byte, afterRetries bool) bool {
		if !utf8.Valid(body) {
			return true
		}
		e := formatGrandSlamHTTPError(int(status), body, afterRetries)
		msg := e.Error()
		if !utf8.ValidString(msg) {
			return false
		}
		if afterRetries && !strings.Contains(msg, "after retries") {
			return false
		}
		if !afterRetries && strings.Contains(msg, "after retries") {
			return false
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatal(err)
	}
}
