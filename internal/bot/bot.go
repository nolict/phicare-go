package bot

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"github.com/abib/phicare-go/internal/wa"
)

const helpText = `Kirim satu atau beberapa nomor, contoh:
+593961004191
+972597353308

Perintah:
/start - mulai
/help - bantuan`

type Bot struct {
	api     *tgbotapi.BotAPI
	engine  *wa.Engine
	method  string
	allowed map[int64]bool
	// checkSem bounds concurrent checks across chats so a burst of messages
	// cannot exhaust proxy sessions or memory.
	checkSem chan struct{}
}

func New(api *tgbotapi.BotAPI, engine *wa.Engine, method string, allowed map[int64]bool) *Bot {
	return &Bot{
		api:      api,
		engine:   engine,
		method:   method,
		allowed:  allowed,
		checkSem: make(chan struct{}, 24),
	}
}

// Run long-polls updates until ctx is cancelled.
func (b *Bot) Run(ctx context.Context) error {
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 30
	updates := b.api.GetUpdatesChan(u)

	var wg sync.WaitGroup
	for {
		select {
		case <-ctx.Done():
			b.api.StopReceivingUpdates()
			wg.Wait()
			return nil
		case update, ok := <-updates:
			if !ok {
				wg.Wait()
				return nil
			}
			if update.Message == nil || update.Message.Chat == nil {
				continue
			}
			msg := update.Message
			wg.Add(1)
			go func() {
				defer wg.Done()
				b.handle(ctx, msg)
			}()
		}
	}
}

func (b *Bot) handle(ctx context.Context, msg *tgbotapi.Message) {
	chatID := msg.Chat.ID
	if len(b.allowed) > 0 && !b.allowed[chatID] {
		b.reply(chatID, "Chat ini tidak diizinkan memakai bot.")
		return
	}
	if msg.IsCommand() {
		switch msg.Command() {
		case "start", "help":
			b.reply(chatID, helpText)
		default:
			b.reply(chatID, helpText)
		}
		return
	}

	numbers := wa.ExtractNumbers(msg.Text)
	if len(numbers) == 0 {
		b.reply(chatID, helpText)
		return
	}
	if len(numbers) > 100 {
		b.reply(chatID, "Maksimal 100 nomor per pesan.")
		numbers = numbers[:100]
	}

	// Check numbers in parallel so a batch finishes at roughly the latency of
	// its slowest number instead of the sum of all numbers.
	var wg sync.WaitGroup
	for _, number := range numbers {
		wg.Add(1)
		go func(number string) {
			defer wg.Done()
			select {
			case b.checkSem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-b.checkSem }()
			b.reply(chatID, b.checkString(ctx, number))
		}(number)
	}
	wg.Wait()
}

func (b *Bot) checkString(ctx context.Context, number string) string {
	started := time.Now()
	checkCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	out, err := b.engine.Check(checkCtx, number)
	elapsed := time.Since(started).Round(100 * time.Millisecond)
	if err != nil {
		return fmt.Sprintf("%s\nerror: %s", number, err)
	}
	if out.Result == nil {
		msg := "no usable response"
		if len(out.Attempts) > 0 && out.Attempts[len(out.Attempts)-1].Err != "" {
			msg = out.Attempts[len(out.Attempts)-1].Err
		}
		return fmt.Sprintf("%s\nerror: %s\nwaktu: %s", number, msg, elapsed)
	}
	return FormatResult(number, out.Result, len(out.Attempts), elapsed)
}

// FormatResult renders one check result as plain Telegram text.
func FormatResult(number string, r *wa.CheckResult, tries int, elapsed time.Duration) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "%s\nstatus: %s", number, r.Status)
	switch {
	case wa.IsAuthenticResult(r) || r.Status == wa.StatusNumberBlocked:
		sb.WriteString(" (authentic)")
	case r.LikelyRateLimited:
		sb.WriteString(" (placeholder, IP terfilter)")
	case r.Status == wa.StatusBlocked:
		sb.WriteString(" (IP terblokir)")
	}
	if r.Reason != "" {
		fmt.Fprintf(&sb, "\nreason: %s", r.Reason)
	}
	fmt.Fprintf(&sb, "\nsms: %s\nvoice: %s\nflash: %s\nwa_old: %s",
		formatWait(r.SMSWait), formatWait(r.VoiceWait), formatWait(r.FlashWait), formatWait(r.WaOldWait))
	if r.RetryAfter != nil {
		fmt.Fprintf(&sb, "\nretry_after: %s", formatWait(r.RetryAfter))
	}
	fmt.Fprintf(&sb, "\ntry: %d, waktu: %s", tries, elapsed.Round(100*time.Millisecond))
	return sb.String()
}

func formatWait(v *int64) string {
	if v == nil {
		return "-"
	}
	s := *v
	if s < 0 {
		return fmt.Sprintf("%ds", s)
	}
	switch {
	case s >= 3600:
		return fmt.Sprintf("%dh%dm", s/3600, (s%3600)/60)
	case s >= 60:
		return fmt.Sprintf("%dm%ds", s/60, s%60)
	default:
		return fmt.Sprintf("%ds", s)
	}
}

func (b *Bot) reply(chatID int64, text string) {
	msg := tgbotapi.NewMessage(chatID, text)
	if _, err := b.api.Send(msg); err != nil {
		log.Printf("send message to %d failed: %v", chatID, err)
	}
}
