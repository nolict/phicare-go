package bot

import (
	"fmt"
	"html"
	"sort"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"github.com/abib/phicare-go/internal/wa"
)

const divider = "────────────"

func esc(s string) string {
	return html.EscapeString(s)
}

func bold(s string) string {
	return "<b>" + esc(s) + "</b>"
}

func code(s string) string {
	return "<code>" + esc(s) + "</code>"
}

func textDenied() string {
	return bold("Akses ditolak") + "\n" + divider + "\nChat ini tidak diizinkan memakai bot."
}

func textCancelled() string {
	return bold("Dibatalkan") + "\n" + divider + "\nInput dibatalkan. Kembali ke menu utama."
}

func textUnknownAction() string {
	return bold("Aksi tidak dikenal") + "\n" + divider + "\nGunakan /start untuk membuka menu."
}

func textBusy() string {
	return bold("Masih ada proses berjalan") + "\n" + divider + "\nTunggu proses sebelumnya selesai atau tekan Batalkan."
}

func textMainMenu() string {
	return strings.Join([]string{
		bold("WhatsApp Checker"),
		divider,
		"Kirim nomor langsung untuk " + bold("Detect Cooldown") + ".",
		"Pilih menu di bawah untuk memulai.",
	}, "\n")
}

func textHelp() string {
	return strings.Join([]string{
		bold("Bantuan"),
		divider,
		bold("Detect Cooldown"),
		"Kirim satu atau beberapa nomor. Bot mengembalikan status cooldown OTP.",
		"Format yang didukung:",
		code("+628123456789"),
		code("+628123456789, +628987654321"),
		"Baris berlabel " + code("Nomor: +628123456789") + " juga didukung.",
		"",
		bold("Limit Nomor"),
		"Pilih metode, lalu kirim satu nomor. Bot mengirim OTP berulang untuk",
		"menentukan apakah nomor sudah terkena limit.",
		"",
		bold("Perintah"),
		"/start - menu utama",
		"/detect - mulai detect cooldown",
		"/limit - uji limit nomor",
		"/cancel - batalkan input",
		"/help - bantuan",
		"",
		bold("Catatan"),
		"Placeholder (IP terfilter) dilaporkan sebagai gagal, bukan cooldown asli.",
	}, "\n")
}

func textDetectPrompt() string {
	return strings.Join([]string{
		bold("Detect Cooldown"),
		divider,
		"Kirim satu atau beberapa nomor. Contoh:",
		code("+628123456789"),
		code("+628123456789, +628987654321"),
		"",
		"Bisa juga baris " + code("Nomor: +628123456789") + " atau tempel hasil cek bio.",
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

func textLimitMenu() string {
	return strings.Join([]string{
		bold("Limit Nomor"),
		divider,
		"Pilih metode pengiriman OTP yang akan diuji.",
	}, "\n")
}

func textLimitPrompt(key string) string {
	return strings.Join([]string{
		bold("Limit Nomor — " + limitOptionLabel(key)),
		divider,
		"Kirim satu nomor yang akan diuji.",
		"Contoh: " + code("+628123456789"),
	}, "\n")
}

func textDetectProgress(done, total int) string {
	return strings.Join([]string{
		bold("Detect Cooldown"),
		divider,
		fmt.Sprintf("Memeriksa: %s dari %s", bold(fmt.Sprint(done)), bold(fmt.Sprint(total))),
	}, "\n")
}

func textLimitProgress(label, number string, attempt, attempts int, stage string) string {
	return strings.Join([]string{
		bold("Limit Nomor — " + label),
		divider,
		"Nomor: " + code(number),
		fmt.Sprintf("Request: %s", bold(fmt.Sprintf("%d/%d", attempt, attempts))),
		"Status: " + esc(stage),
	}, "\n")
}

func mainMenuKeyboard() *tgbotapi.InlineKeyboardMarkup {
	kb := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Detect Cooldown", "menu:detect"),
			tgbotapi.NewInlineKeyboardButtonData("Limit Nomor", "menu:limit"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Bantuan", "menu:help"),
		),
	)
	return &kb
}

func backKeyboard() *tgbotapi.InlineKeyboardMarkup {
	kb := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Kembali ke Menu", "menu:main"),
		),
	)
	return &kb
}

func limitMenuKeyboard() *tgbotapi.InlineKeyboardMarkup {
	kb := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("SMS", "limit:sms"),
			tgbotapi.NewInlineKeyboardButtonData("Panggilan Suara", "limit:voice"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Flash Call", "limit:flash"),
			tgbotapi.NewInlineKeyboardButtonData("Device", "limit:device"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Kembali ke Menu", "menu:main"),
		),
	)
	return &kb
}

func cancelKeyboard() *tgbotapi.InlineKeyboardMarkup {
	kb := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Batalkan", "cancel:op"),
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
			return "nomor diblokir"
		case r.CustomBlockScreen:
			return "ditolak sementara"
		default:
			return ""
		}
	case sectionUnregistered:
		return "tidak terdaftar"
	case sectionFailed:
		if r.LikelyRateLimited || r.Status == wa.StatusRateLimited {
			return "placeholder (IP terfilter)"
		}
		return truncate(friendlyReason(r.Reason), 120)
	default:
		return ""
	}
}

func friendlyReason(reason string) string {
	switch {
	case reason == "":
		return "tidak ada respons"
	case reason == "no_routes":
		return "tidak ada rute"
	case reason == "too_recent":
		return "terlalu sering diminta"
	case reason == "too_many":
		return "terlalu banyak permintaan"
	case reason == "incorrect":
		return "nomor tidak terdaftar"
	case reason == "blocked":
		return "diblokir"
	case reason == "old_version":
		return "versi aplikasi kedaluwarsa"
	case reason == "bad_token":
		return "token tidak valid"
	case reason == "temporarily_unavailable":
		return "server sementara tidak tersedia"
	case strings.HasSuffix(reason, "_disabled"):
		return "metode dinonaktifkan"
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

	lines := []string{
		bold("Hasil Detect Cooldown"),
		divider,
		fmt.Sprintf("Nomor: %s", bold(fmt.Sprintf("%d dari %d", len(rows), len(rows)+leftover))),
		fmt.Sprintf("Ready OTP: %s", bold(fmt.Sprint(len(groups[sectionReady])))),
		fmt.Sprintf("Cooldown: %s", bold(fmt.Sprint(len(groups[sectionCooldown])))),
		fmt.Sprintf("Blocked: %s", bold(fmt.Sprint(len(groups[sectionBlocked])))),
		fmt.Sprintf("Tidak Terdaftar: %s", bold(fmt.Sprint(len(groups[sectionUnregistered])))),
		fmt.Sprintf("Gagal: %s", bold(fmt.Sprint(len(groups[sectionFailed])))),
		fmt.Sprintf("Waktu: %s", bold(formatElapsed(elapsed))),
	}

	sections := []struct {
		key   detectSection
		label string
		glyph string
	}{
		{sectionReady, "Ready OTP", "✅"},
		{sectionCooldown, "Cooldown", "⏳"},
		{sectionBlocked, "Blocked", "⛔"},
		{sectionUnregistered, "Tidak Terdaftar", "❔"},
		{sectionFailed, "Gagal Dicek", "⚠️"},
	}
	for _, section := range sections {
		items := groups[section.key]
		if len(items) == 0 {
			continue
		}
		lines = append(lines, "", "○ "+bold(section.label))
		for _, row := range items {
			detail := rowDetail(row, method)
			line := fmt.Sprintf("%s %s", code(row.Number), section.glyph)
			if detail != "" {
				line += " " + esc(detail)
			}
			lines = append(lines, line)
		}
	}
	if leftover > 0 {
		lines = append(lines, "", divider,
			bold(fmt.Sprintf("Belum diperiksa: %d nomor", leftover)),
			"Kirim ulang sisa nomor untuk melanjutkan.")
	}
	return strings.Join(lines, "\n")
}
