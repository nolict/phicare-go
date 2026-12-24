package bot

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/abib/phicare-go/internal/wa"
)

func TestParseNumbersLabeledIgnoresMetadata(t *testing.T) {
	text := `[1] Nomor: +628123456789
Bio: hello
Set: 22/08/2026 17:34:55`
	got := parseNumbers(text)
	want := []string{"+628123456789"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseNumbersMultipleAndDedupe(t *testing.T) {
	got := parseNumbers("+628123456789, 08123456789; +628987654321")
	want := []string{"+628123456789", "+628987654321"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestFormatWait(t *testing.T) {
	cases := map[int64]string{
		0:    "0d",
		45:   "45d",
		79:   "1m 19d",
		139:  "2m 19d",
		3661: "1j 1m 1d",
	}
	for seconds, want := range cases {
		if got := formatWait(seconds); got != want {
			t.Errorf("formatWait(%d) = %q, want %q", seconds, got, want)
		}
	}
}

func TestDetectResultGroupsAndNeverMarksPlaceholderAsCooldown(t *testing.T) {
	rows := []detectRow{
		{Number: "+593961004191", Result: &wa.CheckResult{
			Status: wa.StatusCooldown, Authentic: true, Reason: "too_many", WaOldWait: new(int64(139)),
		}},
		{Number: "+593961006253", Result: &wa.CheckResult{
			Status: wa.StatusRateLimited, LikelyRateLimited: true, Reason: "no_routes",
		}},
		{Number: "+593961007249", Result: &wa.CheckResult{
			Status: wa.StatusNumberBlocked, NumberBlocked: true,
		}},
		{Number: "+593961008000", Result: &wa.CheckResult{Status: wa.StatusOK}, Err: ""},
	}
	out := textDetectResult(rows, wa.MethodWAOld, 4200*time.Millisecond, 0)
	for _, want := range []string{
		"Hasil Detect Cooldown",
		"Ready OTP: <b>1</b>",
		"Cooldown: <b>1</b>",
		"Blocked: <b>1</b>",
		"Gagal: <b>1</b>",
		"<code>+593961004191</code> ⏳ 2m 19d",
		"<code>+593961006253</code> ⚠️ placeholder (IP terfilter)",
		"<code>+593961007249</code> ⛔ nomor diblokir",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	cooldownIdx := strings.Index(out, "○ <b>Cooldown</b>")
	failedIdx := strings.Index(out, "○ <b>Gagal Dicek</b>")
	if cooldownIdx < 0 || failedIdx < 0 {
		t.Fatalf("expected sections in:\n%s", out)
	}
	if strings.Contains(out[cooldownIdx:failedIdx], "+593961006253") {
		t.Fatalf("placeholder leaked into cooldown section:\n%s", out)
	}
}

func TestDetectResultCooldownFallsBackToPositiveWait(t *testing.T) {
	rows := []detectRow{
		{Number: "+972598493690", Result: &wa.CheckResult{
			Status:    wa.StatusCooldown,
			Authentic: true,
			Reason:    "too_many",
			WaOldWait: new(int64(-1)),
			SMSWait:   new(int64(45)),
		}},
	}
	out := textDetectResult(rows, wa.MethodWAOld, time.Second, 0)
	if !strings.Contains(out, "<code>+972598493690</code> ⏳ 45d") {
		t.Fatalf("expected fallback SMS wait, got:\n%s", out)
	}
	if strings.Contains(out, "tidak tersedia") {
		t.Fatalf("negative wait leaked into cooldown detail:\n%s", out)
	}
}

func TestDetectResultSortsCooldownByWait(t *testing.T) {
	rows := []detectRow{
		{Number: "+593961000001", Result: &wa.CheckResult{Status: wa.StatusCooldown, Authentic: true, WaOldWait: new(int64(200))}},
		{Number: "+593961000002", Result: &wa.CheckResult{Status: wa.StatusCooldown, Authentic: true, WaOldWait: new(int64(30))}},
	}
	out := textDetectResult(rows, wa.MethodWAOld, time.Second, 0)
	first := strings.Index(out, "+593961000002")
	second := strings.Index(out, "+593961000001")
	if first < 0 || second < 0 || first > second {
		t.Fatalf("cooldowns not sorted ascending:\n%s", out)
	}
}

func TestLimitResult(t *testing.T) {
	opt, _ := limitOptionByKey("sms")
	out := textLimitResult("+628123456789", opt, limitOutcome{
		Verdict:  verdictLimit,
		Wait:     new(int64(310)),
		Attempts: 2,
		Total:    limitAttempts,
		Elapsed:  3*time.Second + 200*time.Millisecond,
	})
	for _, want := range []string{
		"Limit Nomor — SMS",
		"<code>+628123456789</code>",
		"Hasil: <b>LIMIT</b>",
		"Cooldown: <b>5m 10d</b>",
		"Request: <b>2/10</b>",
		"Waktu: <b>3.2s</b>",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestSplitMessageRespectsLimit(t *testing.T) {
	var lines []string
	for range 100 {
		lines = append(lines, strings.Repeat("x", 80))
	}
	chunks := splitMessage(strings.Join(lines, "\n"), 500)
	if len(chunks) < 2 {
		t.Fatalf("expected split, got %d chunk(s)", len(chunks))
	}
	for _, chunk := range chunks {
		if len(chunk) > 500 {
			t.Fatalf("chunk too large: %d", len(chunk))
		}
	}
}
