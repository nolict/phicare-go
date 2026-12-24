package wa

import (
	"encoding/json"
	"testing"
)

func TestBuildTokenFixedVersion(t *testing.T) {
	// Matches tests/typescript/units.test.ts vector from ../phicare (version 2.26.33.73).
	got := BuildToken("2.26.33.73", DefaultWATokenSalt, "6281234567890")
	if got != "edfd27c0806f847a419616621f7c966c" {
		t.Fatalf("token mismatch for pinned version: %s", got)
	}
}

func TestParsePhoneEcuador(t *testing.T) {
	p, err := ParsePhone("+593961004191")
	if err != nil {
		t.Fatal(err)
	}
	if p.CountryCode != "593" || p.NationalNumber != "961004191" {
		t.Fatalf("unexpected parse: %+v", p)
	}
}

func decode(t *testing.T, s string) map[string]any {
	t.Helper()
	dec := json.NewDecoder(stringsReader(s))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestNormalizeAuthenticCooldown(t *testing.T) {
	raw := decode(t, `{"reason":"too_many","sms_wait":40169,"voice_wait":0,"flash_wait":0,"fallback_methods":["sms","voice"]}`)
	r := NormalizeResponse(raw)
	if r.Status != StatusCooldown || !r.Authentic || r.LikelyRateLimited {
		t.Fatalf("unexpected: %+v", r)
	}
	if r.SMSWait == nil || *r.SMSWait != 40169 {
		t.Fatalf("sms wait wrong: %+v", r.SMSWait)
	}
}

func TestNormalizePlaceholderIsRateLimited(t *testing.T) {
	raw := decode(t, `{"reason":"too_recent","sms_wait":300,"voice_wait":300,"flash_wait":300}`)
	r := NormalizeResponse(raw)
	if r.Status != StatusRateLimited || r.Authentic || !r.LikelyRateLimited {
		t.Fatalf("unexpected: %+v", r)
	}
	if IsConclusiveResult(r) {
		t.Fatal("placeholder must not be conclusive")
	}
}

func TestNormalizeNumberBlocked(t *testing.T) {
	raw := decode(t, `{"reason":"blocked","violation_type":14,"in_app_ban_appeal":1,"login":"593961007249"}`)
	r := NormalizeResponse(raw)
	if r.Status != StatusNumberBlocked || !r.NumberBlocked {
		t.Fatalf("unexpected: %+v", r)
	}
}

func TestNormalizeUnregisteredAndOK(t *testing.T) {
	if r := NormalizeResponse(decode(t, `{"reason":"incorrect"}`)); r.Status != StatusUnregistered {
		t.Fatalf("expected unregistered, got %s", r.Status)
	}
	raw := decode(t, `{"reason":"too_many","sms_wait":0,"voice_wait":0,"flash_wait":0,"fallback_methods":[]}`)
	if r := NormalizeResponse(raw); r.Status != StatusOK {
		t.Fatalf("expected ok, got %s", r.Status)
	}
}

func TestExtractNumbers(t *testing.T) {
	got := ExtractNumbers("cek +593961004191 dan +972597353308, plus 593961004419. bukan 12345")
	want := []string{"+593961004191", "+972597353308", "+593961004419"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestNormalizeNoRoutesPlaceholder(t *testing.T) {
	raw := decode(t, `{"reason":"no_routes","sms_wait":3600,"voice_wait":3600,"flash_wait":3600,"wa_old_wait":3600,"retry_after":3600}`)
	r := NormalizeResponse(raw)
	if r.Status != StatusRateLimited || IsAuthenticResult(r) {
		t.Fatalf("unexpected: %+v", r)
	}
}
