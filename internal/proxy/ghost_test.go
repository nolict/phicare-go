package proxy

import (
	"strings"
	"testing"
)

func TestSessionBuilder(t *testing.T) {
	b, err := Parse("http://res-us:secret@gate.ghostproxies.net:8080")
	if err != nil {
		t.Fatal(err)
	}
	got := b.WithSession("pc123")
	// URL-encoding keeps userinfo valid; host and port must stay intact.
	if !strings.Contains(got, "res-us-session-pc123:secret@gate.ghostproxies.net:8080") {
		t.Fatalf("unexpected session url: %s", got)
	}
	if strings.Contains(got, "res-us-session-pc123-session-") {
		t.Fatalf("session suffix duplicated: %s", got)
	}
}

func TestSessionBuilderStripsExistingSession(t *testing.T) {
	b, err := Parse("http://res-us-session-old:secret@gate.ghostproxies.net:8080")
	if err != nil {
		t.Fatal(err)
	}
	got := b.WithSession("new")
	if !strings.Contains(got, "res-us-session-new:secret@") {
		t.Fatalf("unexpected: %s", got)
	}
}

func TestParseRejectsMissingCredentials(t *testing.T) {
	if _, err := Parse("http://gate.ghostproxies.net:8080"); err == nil {
		t.Fatal("expected error for missing credentials")
	}
}

func TestMask(t *testing.T) {
	masked := Mask("http://res-us:secret@gate.ghostproxies.net:8080")
	if strings.Contains(masked, "secret") || !strings.Contains(masked, "redacted") {
		t.Fatalf("unexpected mask: %s", masked)
	}
}
