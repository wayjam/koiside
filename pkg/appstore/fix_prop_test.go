package appstore

import (
	"net/http"
	"strings"
	"testing"
	"testing/quick"
)

// Property test for commit 85cd7a6: transient edge response classification.
func TestIsTransientAuthResponseProperty(t *testing.T) {
	redirects := []int{301, 302, 303, 307, 308}
	for _, code := range redirects {
		if !isTransientAuthResponse(rawResponse{Status: code, Headers: http.Header{}}) {
			t.Fatalf("redirect %d without Location must be transient", code)
		}
		h := http.Header{}
		h.Set("Location", "https://buy.itunes.apple.com/WebObjects/MZFinance.woa/wa/authenticate")
		if isTransientAuthResponse(rawResponse{Status: code, Headers: h}) {
			t.Fatalf("redirect %d with Location must not be transient", code)
		}
	}

	prop := func(body []byte, hasPlist bool) bool {
		if hasPlist {
			body = append(append([]byte{}, body...), []byte("<plist version=\"1.0\">")...)
		} else if strings.Contains(string(body), "<plist") {
			return true
		}
		got := isTransientAuthResponse(rawResponse{Status: http.StatusForbidden, Body: body})
		return got == !hasPlist
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatal(err)
	}
}

// Property test for commit f4cf39d: structured Store errors must never trigger download fallback.
func TestNeedsDownloadFallbackProperty(t *testing.T) {
	if !NeedsDownloadFallback(map[string]any{"failureType": "5002"}) {
		t.Fatal("failureType 5002 should trigger fallback")
	}
	if NeedsDownloadFallback(map[string]any{"failureType": "9610"}) {
		t.Fatal("failureType 9610 must not trigger fallback")
	}
	if NeedsDownloadFallback(map[string]any{"dialog": map[string]any{"explanation": "err"}}) {
		t.Fatal("dialog error must not trigger fallback")
	}
	if NeedsDownloadFallback(map[string]any{"status": int64(1)}) {
		t.Fatal("non-zero status must not trigger fallback")
	}
}
