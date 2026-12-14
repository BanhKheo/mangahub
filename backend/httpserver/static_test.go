package httpserver

import (
	"strings"
	"testing"
)

func TestUIPolicyNamesSocketsForAPlainHost(t *testing.T) {
	p := uiPolicy("localhost:8080")
	if !strings.Contains(p, "connect-src 'self' ws://localhost:8080 wss://localhost:8080;") {
		t.Fatalf("policy = %q", p)
	}
	if strings.Contains(p, "unsafe-inline") {
		t.Fatalf("policy allows inline code: %q", p)
	}
}

func TestUIPolicyIgnoresAHostThatWouldAddDirectives(t *testing.T) {
	p := uiPolicy("evil.example; script-src *")
	if strings.Contains(p, "evil") || !strings.Contains(p, "connect-src 'self';") {
		t.Fatalf("policy = %q", p)
	}
}
