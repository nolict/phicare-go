package bot

import (
	"strings"
	"testing"
	"time"

	"github.com/abib/phicare-go/internal/wa"
)

func TestFormatResultCooldown(t *testing.T) {
	r := &wa.CheckResult{
		Status:    wa.StatusCooldown,
		Reason:    "too_many",
		Authentic: true,
		SMSWait:   new(int64(79)),
		VoiceWait: new(int64(0)),
		FlashWait: new(int64(0)),
		WaOldWait: new(int64(139)),
	}
	out := FormatResult("+593961004191", r, 2, 4200*time.Millisecond)
	for _, want := range []string{
		"+593961004191", "status: cooldown (authentic)", "reason: too_many",
		"sms: 1m19s", "wa_old: 2m19s", "try: 2", "waktu: 4.2s",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestFormatResultPlaceholder(t *testing.T) {
	r := &wa.CheckResult{Status: wa.StatusRateLimited, LikelyRateLimited: true, Reason: "no_routes"}
	out := FormatResult("+593961006253", r, 6, 12*time.Second)
	if !strings.Contains(out, "placeholder") {
		t.Fatalf("expected placeholder marker:\n%s", out)
	}
}

func TestFormatResultNumberBlocked(t *testing.T) {
	r := &wa.CheckResult{Status: wa.StatusNumberBlocked, NumberBlocked: true}
	out := FormatResult("+593961007249", r, 1, 800*time.Millisecond)
	if !strings.Contains(out, "number_blocked (authentic)") {
		t.Fatalf("unexpected:\n%s", out)
	}
}
