package bot

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/abib/phicare-go/internal/db"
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
		"Detect Cooldown",
		"Ready OTP: 1",
		"Cooldown: 1",
		"Blocked: 1",
		"Failed: 1",
		"• <code>+593961004191</code> — 2m 19d",
		"• <code>+593961006253</code> — placeholder (filtered IP)",
		"• <code>+593961007249</code> — number blocked",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	cooldownIdx := strings.Index(out, "<b>Cooldown</b>")
	failedIdx := strings.Index(out, "<b>Failed</b>")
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
	if !strings.Contains(out, "• <code>+972598493690</code> — 45d") {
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
		"Limit Check",
		"Method: SMS",
		"<code>+628123456789</code>",
		"Result: <b>Limit Detected</b>",
		"Cooldown: <b>5m 10d</b>",
		"Request: <b>2/10</b>",
		"Time: <b>3.2s</b>",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestEffectiveRole(t *testing.T) {
	b := New(Config{OwnerIDs: []int64{99}})
	future := time.Now().Add(time.Hour)
	past := time.Now().Add(-time.Hour)
	cases := []struct {
		name string
		user db.User
		want Role
	}{
		{"env owner", db.User{TelegramID: 99, Role: db.RoleMember}, RoleOwner},
		{"owner", db.User{TelegramID: 1, Role: db.RoleOwner}, RoleOwner},
		{"admin", db.User{TelegramID: 2, Role: db.RoleAdmin}, RoleAdmin},
		{"active vip", db.User{TelegramID: 4, Role: db.RoleVIP, VIPExpiresAt: &future}, RoleVIP},
		{"expired vip", db.User{TelegramID: 5, Role: db.RoleVIP, VIPExpiresAt: &past}, RoleMember},
		{"member", db.User{TelegramID: 6, Role: db.RoleMember}, RoleMember},
	}
	for _, tc := range cases {
		if got := b.effectiveRole(tc.user); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestSettingsNormalize(t *testing.T) {
	cfg := db.Settings{
		MemberBatch:          0,
		VIPBatch:             500,
		AdminBatch:           70,
		MemberDetectCooldown: -3,
		MemberLimitCooldown:  900,
		VIPDetectCooldown:    10,
		VIPLimitCooldown:     5000,
	}.Normalize()
	if cfg.MemberBatch != 1 || cfg.VIPBatch != 100 || cfg.AdminBatch != 70 {
		t.Errorf("batch clamp wrong: %+v", cfg)
	}
	if cfg.MemberDetectCooldown != 0 || cfg.MemberLimitCooldown != 900 ||
		cfg.VIPDetectCooldown != 10 || cfg.VIPLimitCooldown != 3600 {
		t.Errorf("cooldown clamp wrong: %+v", cfg)
	}
}

func TestParseChatTarget(t *testing.T) {
	cases := []struct {
		raw      string
		wantID   int64
		wantUser string
		wantErr  bool
	}{
		{"-1001234567890", -1001234567890, "", false},
		{"@mychannel", 0, "mychannel", false},
		{"https://t.me/mychannel", 0, "mychannel", false},
		{"https://t.me/c/1234567890/5", -1001234567890, "", false},
		{"https://t.me/+abc", 0, "", true},
		{"not-a-chat", 0, "", true},
	}
	for _, tc := range cases {
		got, err := parseChatTarget(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("%s: expected error", tc.raw)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: unexpected error %v", tc.raw, err)
			continue
		}
		if got.ID != tc.wantID || got.Username != tc.wantUser {
			t.Errorf("%s: got %+v, want id=%d user=%q", tc.raw, got, tc.wantID, tc.wantUser)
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
