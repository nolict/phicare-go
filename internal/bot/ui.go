package bot

import (
	"fmt"
	"html"
	"sort"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"github.com/abib/phicare-go/internal/db"
	"github.com/abib/phicare-go/internal/wa"
)

const divider = "────────────"

var wibZone = time.FixedZone("WIB", 7*3600)

func formatTimeWIB(t time.Time) string {
	return t.In(wibZone).Format("2006-01-02 15:04") + " WIB"
}

func todayWIB() string {
	return time.Now().In(wibZone).Format("2006-01-02")
}

func esc(s string) string {
	return html.EscapeString(s)
}

func bold(s string) string {
	return "<b>" + esc(s) + "</b>"
}

func code(s string) string {
	return "<code>" + esc(s) + "</code>"
}

func header(title, subtitle string) string {
	if subtitle == "" {
		return bold(title)
	}
	return bold(title) + "\n<blockquote>" + esc(subtitle) + "</blockquote>"
}

func quote(lines ...string) string {
	return "<blockquote>" + strings.Join(lines, "\n") + "</blockquote>"
}

func textDenied() string {
	return header("Access Denied", "This chat is not allowed to use the bot.")
}

func textCancelled() string {
	return header("Cancelled", "Input cancelled. Returning to main menu.")
}

func textUnknownAction() string {
	return header("Unknown Action", "Use /start to open the main menu.")
}

func textBusy() string {
	return header("Operation Running", "Wait for the current operation or press Cancel.")
}

func textDBError() string {
	return header("System Error", "Database is unavailable. Try again later.")
}

func textAdminOnly() string {
	return header("Access Denied", "This menu is restricted to administrators.")
}

func textCooldown(remaining time.Duration) string {
	secs := int64(remaining.Seconds()) + 1
	return header("Cooldown Active", "Wait "+formatWait(secs)+" before sending again.")
}

func formatAccessTree(info accessInfo) []string {
	total := "Unlimited"
	if !info.Unlimited {
		total = fmt.Sprint(info.TotalRemaining)
	}
	cooldown := fmt.Sprintf("%d seconds", int(info.Cooldown.Seconds()))
	return []string{
		fmt.Sprintf("├ Total Limit: %s", bold(total)),
		fmt.Sprintf("├ Batch Limit: %s numbers", bold(fmt.Sprint(info.BatchLimit))),
		fmt.Sprintf("├ Cooldown: %s", bold(cooldown)),
		fmt.Sprintf("╰ Active Until: %s", bold(info.ActiveUntil)),
	}
}

func textMainMenu(info accessInfo) string {
	lines := append([]string{"Main Menu"}, formatAccessTree(info)...)
	return strings.Join([]string{
		bold("WhatsApp Checker"),
		quote(lines...),
		"",
		"Send numbers directly for " + bold("Detect Cooldown") + ", or choose a menu below.",
	}, "\n")
}

func textAccount(user db.User, info accessInfo, daily, lifetime db.UsageTotals) string {
	username := "not set"
	if user.Username != "" {
		username = "@" + user.Username
	}
	profile := []string{
		fmt.Sprintf("User ID: %s", code(fmt.Sprint(user.TelegramID))),
		"Username: " + esc(username),
		fmt.Sprintf("Role: %s", bold(info.Role.Label())),
	}
	profile = append(profile, formatAccessTree(info)...)
	return strings.Join([]string{
		header("Account", "Profile and usage"),
		"",
		quote(profile...),
		"",
		bold("Usage"),
		fmt.Sprintf("Today: %s detect · %s limit", bold(fmt.Sprint(daily.Detect)), bold(fmt.Sprint(daily.Limit))),
		fmt.Sprintf("Total: %s detect · %s limit", bold(fmt.Sprint(lifetime.Detect)), bold(fmt.Sprint(lifetime.Limit))),
	}, "\n")
}

func textHelp() string {
	return strings.Join([]string{
		header("Help", "Quick usage guide"),
		"",
		bold("Detect Cooldown"),
		"Send one or more numbers. The bot returns OTP cooldown status.",
		"Supported formats:",
		code("+628123456789"),
		code("+628123456789, +628987654321"),
		"Labeled line " + code("Nomor: +628123456789") + " is also supported.",
		"",
		bold("Limit Check"),
		"Choose a method, then send one number. The bot repeats OTP requests to detect the limit.",
		"",
		bold("Commands"),
		"/start — main menu",
		"/detect — detect cooldown",
		"/limit — limit check",
		"/account — account and role",
		"/admin — admin panel",
		"/cancel — cancel input",
		"/help — help",
		"",
		bold("Note"),
		"Placeholder (filtered IP) is reported as failed, not a real cooldown.",
	}, "\n")
}

func textDetectPrompt(role Role, quota int) string {
	return strings.Join([]string{
		header("Detect Cooldown", "Check OTP cooldown on multiple numbers"),
		"",
		quote(
			fmt.Sprintf("Max: %d numbers / request", quota),
			"Role: "+role.Label(),
		),
		"",
		"Send one or more numbers. Example:",
		code("+628123456789"),
		code("+628123456789, +628987654321"),
		"",
		"Labeled line " + code("Nomor: +628123456789") + " or bio check results also work.",
	}, "\n")
}

var limitOptions = []limitOption{
	{Key: "sms", Label: "SMS", Method: wa.MethodSMS},
	{Key: "voice", Label: "Panggilan Suara", Method: wa.MethodVoice},
	{Key: "flash", Label: "Flash Call", Method: wa.MethodFlash},
	{Key: "device", Label: "Device", Method: wa.MethodWAOld, Device: true},
}

type limitOption struct {
	Key    string
	Label  string
	Method string
	Device bool
}

func limitOptionByKey(key string) (limitOption, bool) {
	for _, opt := range limitOptions {
		if opt.Key == key {
			return opt, true
		}
	}
	return limitOption{}, false
}

func limitOptionLabel(key string) string {
	if opt, ok := limitOptionByKey(key); ok {
		return opt.Label
	}
	return key
}

func textQuotaReached() string {
	return header("Quota Reached", "Your total limit has been used. Contact an admin to increase it.")
}

func detectSectionLabel(section detectSection) string {
	switch section {
	case sectionReady:
		return "Ready OTP"
	case sectionCooldown:
		return "Cooldown"
	case sectionBlocked:
		return "Blocked"
	case sectionUnregistered:
		return "Unregistered"
	default:
		return "Failed"
	}
}

func textDetectLive(rows []detectRow, done, total int, method string) string {
	counts := map[detectSection]int{}
	var completed []detectRow
	for _, row := range rows {
		if row.Number == "" {
			continue
		}
		section := detectSectionOf(row)
		counts[section]++
		completed = append(completed, row)
	}
	lines := []string{
		bold("Detect Cooldown"),
		quote(
			"Status: Processing",
			fmt.Sprintf("Progress: %d / %d numbers", done, total),
			fmt.Sprintf("Ready OTP: %d", counts[sectionReady]),
			fmt.Sprintf("Cooldown: %d", counts[sectionCooldown]),
			fmt.Sprintf("Blocked: %d", counts[sectionBlocked]),
			fmt.Sprintf("Unregistered: %d", counts[sectionUnregistered]),
			fmt.Sprintf("Failed: %d", counts[sectionFailed]),
		),
	}
	if len(completed) == 0 {
		return strings.Join(lines, "\n")
	}
	hidden := 0
	if len(completed) > 40 {
		hidden = len(completed) - 40
		completed = completed[len(completed)-40:]
	}
	lines = append(lines, "", bold("Live Results"))
	if hidden > 0 {
		lines = append(lines, fmt.Sprintf("… %d earlier results", hidden))
	}
	for _, row := range completed {
		section := detectSectionOf(row)
		line := fmt.Sprintf("• %s — %s", code(row.Number), detectSectionLabel(section))
		detail := rowDetail(row, method)
		if detail != "" {
			line += " · " + esc(detail)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func textRetryList(numbers []string) string {
	return strings.Join([]string{
		bold("Retry List"),
		quote("Tap the code below to copy, then resend it to recheck."),
		"",
		"<code>" + esc(strings.Join(numbers, "\n")) + "</code>",
	}, "\n")
}

func textLimitMenu() string {
	return strings.Join([]string{
		header("Limit Check", "Test OTP delivery limit"),
		"",
		"Choose an OTP delivery method.",
	}, "\n")
}

func textLimitPrompt(key string) string {
	return strings.Join([]string{
		header("Limit Check", "Method: "+limitOptionLabel(key)),
		"",
		"Send one number to test.",
		"Example: " + code("+628123456789"),
	}, "\n")
}

func textDetectProgress(done, total int) string {
	return strings.Join([]string{
		bold("Detect Cooldown"),
		quote(
			"Status: Processing",
			fmt.Sprintf("Progress: %d / %d numbers", done, total),
		),
	}, "\n")
}

func textLimitProgress(label, number string, attempt, attempts int, stage string) string {
	return strings.Join([]string{
		bold("Limit Check"),
		quote(
			"Method: "+label,
			"Number: "+code(number),
			"Status: "+esc(stage),
		),
		"",
		fmt.Sprintf("Request: %s", bold(fmt.Sprintf("%d/%d", attempt, attempts))),
	}, "\n")
}

func mainMenuKeyboard(isAdmin bool) *tgbotapi.InlineKeyboardMarkup {
	rows := [][]tgbotapi.InlineKeyboardButton{
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Detect Cooldown", "menu:detect"),
			tgbotapi.NewInlineKeyboardButtonData("Limit Check", "menu:limit"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Account", "menu:account"),
			tgbotapi.NewInlineKeyboardButtonData("Help", "menu:help"),
		),
	}
	if isAdmin {
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Admin Panel", "admin:panel"),
		))
	}
	kb := tgbotapi.NewInlineKeyboardMarkup(rows...)
	return &kb
}

func backKeyboard() *tgbotapi.InlineKeyboardMarkup {
	kb := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Back", "menu:main"),
		),
	)
	return &kb
}

func limitMenuKeyboard() *tgbotapi.InlineKeyboardMarkup {
	kb := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("SMS", "limit:sms"),
			tgbotapi.NewInlineKeyboardButtonData("Voice", "limit:voice"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Flash Call", "limit:flash"),
			tgbotapi.NewInlineKeyboardButtonData("Device", "limit:device"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Back", "menu:main"),
		),
	)
	return &kb
}

func cancelKeyboard() *tgbotapi.InlineKeyboardMarkup {
	kb := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Cancel", "cancel:op"),
		),
	)
	return &kb
}

// formatWait renders seconds as compact Indonesian duration: 1j 2m 3d.
func formatWait(seconds int64) string {
	if seconds < 0 {
		return "tidak tersedia"
	}
	if seconds == 0 {
		return "0d"
	}
	h := seconds / 3600
	m := (seconds % 3600) / 60
	s := seconds % 60
	var parts []string
	if h > 0 {
		parts = append(parts, fmt.Sprintf("%dj", h))
	}
	if m > 0 {
		parts = append(parts, fmt.Sprintf("%dm", m))
	}
	if s > 0 {
		parts = append(parts, fmt.Sprintf("%dd", s))
	}
	return strings.Join(parts, " ")
}

func formatWaitPtr(v *int64) string {
	if v == nil {
		return "-"
	}
	return formatWait(*v)
}

func formatElapsed(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return fmt.Sprintf("%.1fs", d.Seconds())
}

type detectRow struct {
	Number  string
	Result  *wa.CheckResult
	Err     string
	Tries   int
	Elapsed time.Duration
}

type detectSection string

const (
	sectionReady        detectSection = "ready"
	sectionCooldown     detectSection = "cooldown"
	sectionBlocked      detectSection = "blocked"
	sectionUnregistered detectSection = "unregistered"
	sectionFailed       detectSection = "failed"
)

func detectSectionOf(row detectRow) detectSection {
	if row.Err != "" || row.Result == nil {
		return sectionFailed
	}
	r := row.Result
	if r.LikelyRateLimited || r.Status == wa.StatusRateLimited {
		return sectionFailed
	}
	switch r.Status {
	case wa.StatusOK:
		return sectionReady
	case wa.StatusCooldown:
		return sectionCooldown
	case wa.StatusBlocked, wa.StatusNumberBlocked:
		return sectionBlocked
	case wa.StatusUnregistered:
		return sectionUnregistered
	default:
		return sectionFailed
	}
}

// effectiveWait picks the checked method's positive wait, falling back to the
// smallest positive wait across methods. Placeholder/negative wait fields are
// ignored so a real cooldown never renders as "tidak tersedia".
func effectiveWait(r *wa.CheckResult, method string) *int64 {
	if r == nil {
		return nil
	}
	if v := r.WaitFor(method); v != nil && *v > 0 {
		return v
	}
	var best *int64
	for _, v := range []*int64{r.SMSWait, r.VoiceWait, r.FlashWait, r.WaOldWait, r.RetryAfter} {
		if v != nil && *v > 0 && (best == nil || *v < *best) {
			best = v
		}
	}
	return best
}

func rowDetail(row detectRow, method string) string {
	if row.Err != "" {
		return truncate(row.Err, 120)
	}
	if row.Result == nil {
		return "tidak ada respons"
	}
	r := row.Result
	switch detectSectionOf(row) {
	case sectionCooldown:
		if w := effectiveWait(r, method); w != nil {
			return formatWait(*w)
		}
		return ""
	case sectionBlocked:
		switch {
		case r.NumberBlocked || r.Status == wa.StatusNumberBlocked:
			return "number blocked"
		case r.CustomBlockScreen:
			return "temporarily rejected"
		default:
			return ""
		}
	case sectionUnregistered:
		return "unregistered"
	case sectionFailed:
		if r.LikelyRateLimited || r.Status == wa.StatusRateLimited {
			return "placeholder (filtered IP)"
		}
		return truncate(friendlyReason(r.Reason), 120)
	default:
		return ""
	}
}

func friendlyReason(reason string) string {
	switch {
	case reason == "":
		return "no response"
	case reason == "no_routes":
		return "no route"
	case reason == "too_recent":
		return "requested too frequently"
	case reason == "too_many":
		return "too many requests"
	case reason == "incorrect":
		return "number not registered"
	case reason == "blocked":
		return "blocked"
	case reason == "old_version":
		return "outdated app version"
	case reason == "bad_token":
		return "invalid token"
	case reason == "temporarily_unavailable":
		return "server temporarily unavailable"
	case strings.HasSuffix(reason, "_disabled"):
		return "method disabled"
	default:
		return reason
	}
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

func textDetectResult(rows []detectRow, method string, elapsed time.Duration, leftover int) string {
	groups := map[detectSection][]detectRow{}
	for _, row := range rows {
		section := detectSectionOf(row)
		groups[section] = append(groups[section], row)
	}
	sort.SliceStable(groups[sectionCooldown], func(i, j int) bool {
		a := effectiveWait(groups[sectionCooldown][i].Result, method)
		b := effectiveWait(groups[sectionCooldown][j].Result, method)
		av, bv := int64(1<<62), int64(1<<62)
		if a != nil {
			av = *a
		}
		if b != nil {
			bv = *b
		}
		return av < bv
	})

	total := len(rows) + leftover
	lines := []string{
		bold("Detect Cooldown"),
		quote(
			"Status: Completed",
			fmt.Sprintf("Checked: %d / %d numbers", len(rows), total),
			"Time: "+formatElapsed(elapsed),
			"Ready OTP: "+fmt.Sprint(len(groups[sectionReady])),
			"Cooldown: "+fmt.Sprint(len(groups[sectionCooldown])),
			"Blocked: "+fmt.Sprint(len(groups[sectionBlocked])),
			"Unregistered: "+fmt.Sprint(len(groups[sectionUnregistered])),
			"Failed: "+fmt.Sprint(len(groups[sectionFailed])),
		),
	}

	sections := []struct {
		key   detectSection
		label string
	}{
		{sectionReady, "Ready OTP"},
		{sectionCooldown, "Cooldown"},
		{sectionBlocked, "Blocked"},
		{sectionUnregistered, "Unregistered"},
		{sectionFailed, "Failed"},
	}
	for _, section := range sections {
		items := groups[section.key]
		if len(items) == 0 {
			continue
		}
		lines = append(lines, "", bold(section.label))
		for _, row := range items {
			detail := rowDetail(row, method)
			line := fmt.Sprintf("• %s", code(row.Number))
			if detail != "" {
				line += " — " + esc(detail)
			}
			lines = append(lines, line)
		}
	}
	if leftover > 0 {
		lines = append(lines, "",
			bold(fmt.Sprintf("Pending (%d numbers)", leftover)),
			"Send the remaining numbers to continue.")
	}
	return strings.Join(lines, "\n")
}
