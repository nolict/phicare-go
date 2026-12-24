package bot

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/abib/phicare-go/internal/db"
	"github.com/abib/phicare-go/internal/wa"
)

const (
	limitAttempts         = 10
	limitThresholdSeconds = 300
	limitTransientGiveUp  = 3
)

type limitVerdict string

const (
	verdictLimit     limitVerdict = "limit"
	verdictAvailable limitVerdict = "available"
	verdictBlocked   limitVerdict = "blocked"
	verdictDisabled  limitVerdict = "disabled"
	verdictInvalid   limitVerdict = "invalid"
	verdictCancelled limitVerdict = "cancelled"
	verdictError     limitVerdict = "error"
)

type limitOutcome struct {
	Verdict  limitVerdict
	Detail   string
	Wait     *int64
	Attempts int
	Total    int
	Elapsed  time.Duration
}

func (b *Bot) handleLimitInput(ctx context.Context, chatID int64, user db.User, text string) {
	role := b.effectiveRole(user)
	if remaining := b.cooldownRemaining(chatID, "limit", b.limitCooldown(ctx, role)); remaining > 0 {
		b.send(chatID, textCooldown(remaining), backKeyboard())
		return
	}
	info := b.accessInfo(ctx, user)
	if !info.Unlimited && info.TotalRemaining <= 0 {
		b.send(chatID, textQuotaReached(), backKeyboard())
		return
	}
	key := b.limitKey(chatID)
	opt, ok := limitOptionByKey(key)
	if !ok {
		b.setFlow(chatID, flowNone, "")
		b.send(chatID, textLimitMenu(), limitMenuKeyboard())
		return
	}
	numbers := parseNumbers(text)
	if len(numbers) == 0 {
		b.send(chatID, textInvalidNumbers(), backKeyboard())
		return
	}
	if len(numbers) > 1 {
		b.send(chatID, strings.Join([]string{
			bold("Limit Nomor — " + opt.Label),
			divider,
			"Kirim satu nomor saja.",
			"Contoh: " + code("+628123456789"),
		}, "\n"), backKeyboard())
		return
	}
	number := numbers[0]

	opCtx, cleanup, busy := b.beginOperation(ctx, chatID)
	if !busy {
		b.send(chatID, textBusy(), backKeyboard())
		return
	}
	defer cleanup()
	b.markCooldown(chatID, "limit")
	b.setFlow(chatID, flowNone, "")

	msgID, err := b.send(chatID, textLimitProgress(opt.Label, number, 1, limitAttempts, "Menyiapkan"), cancelKeyboard())
	if err != nil {
		return
	}
	b.runLimit(opCtx, chatID, msgID, number, opt, user, role)
}

func (b *Bot) runLimit(ctx context.Context, chatID int64, msgID int, number string, opt limitOption, user db.User, role Role) {
	started := time.Now()
	update := func(attempt int, stage string) {
		_ = b.edit(chatID, msgID,
			textLimitProgress(opt.Label, number, attempt, limitAttempts, stage), cancelKeyboard())
	}
	finish := func(o limitOutcome) {
		o.Total = limitAttempts
		o.Elapsed = time.Since(started)
		b.editOrSend(chatID, msgID, textLimitResult(number, opt, o), backKeyboard())
		if err := b.store.AddUsage(context.Background(), user.TelegramID, todayWIB(), "limit", 1); err != nil {
			b.logError("add limit usage", err)
		}
		details := []string{
			fmt.Sprintf("Number: %s", number),
			fmt.Sprintf("Method: %s", opt.Label),
			fmt.Sprintf("Request: %d/%d", o.Attempts, limitAttempts),
		}
		if o.Wait != nil {
			details = append(details, fmt.Sprintf("Cooldown: %s", formatWait(*o.Wait)))
		}
		if o.Detail != "" {
			details = append(details, fmt.Sprintf("Detail: %s", o.Detail))
		}
		b.sendActivityLog(user, role, "Limit Check", string(o.Verdict), details)
	}

	var bestWait *int64
	transient := 0
	attempt := 0

	for attempt = 1; attempt <= limitAttempts; attempt++ {
		if ctx.Err() != nil {
			finish(limitOutcome{Verdict: verdictCancelled, Attempts: attempt - 1})
			return
		}
		update(attempt, "Sending request")

		roundCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		out, err := b.engine.CheckMethod(roundCtx, number, opt.Method)
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				finish(limitOutcome{Verdict: verdictCancelled, Attempts: attempt})
				return
			}
			finish(limitOutcome{Verdict: verdictError, Detail: truncate(err.Error(), 160), Attempts: attempt})
			return
		}
		if out.Result == nil {
			detail := "no response"
			if len(out.Attempts) > 0 && out.Attempts[len(out.Attempts)-1].Err != "" {
				detail = truncate(out.Attempts[len(out.Attempts)-1].Err, 160)
			}
			finish(limitOutcome{Verdict: verdictError, Detail: detail, Attempts: attempt})
			return
		}
		r := out.Result

		switch {
		case r.Status == wa.StatusInvalid:
			finish(limitOutcome{Verdict: verdictInvalid, Detail: friendlyReason(r.Reason), Attempts: attempt})
			return
		case r.Status == wa.StatusNumberBlocked:
			finish(limitOutcome{Verdict: verdictBlocked, Detail: "number blocked by WhatsApp", Attempts: attempt})
			return
		case r.CustomBlockScreen:
			finish(limitOutcome{
				Verdict:  verdictBlocked,
				Detail:   "WhatsApp temporarily rejected the request; wait a few hours",
				Attempts: attempt,
			})
			return
		case r.Status == wa.StatusBlocked:
			finish(limitOutcome{Verdict: verdictBlocked, Detail: "IP blocked", Attempts: attempt})
			return
		case strings.HasSuffix(r.Reason, "_disabled"):
			finish(limitOutcome{Verdict: verdictDisabled, Detail: friendlyReason(r.Reason), Attempts: attempt})
			return
		case r.Reason == "temporarily_unavailable":
			transient++
			if transient >= limitTransientGiveUp || attempt >= limitAttempts {
				finish(limitOutcome{
					Verdict:  verdictError,
					Detail:   "server temporarily unavailable",
					Attempts: attempt,
				})
				return
			}
			continue
		}
		transient = 0

		if r.LikelyRateLimited || r.Status == wa.StatusRateLimited || !wa.IsAuthenticResult(r) {
			if attempt >= limitAttempts {
				finish(limitOutcome{
					Verdict:  verdictError,
					Detail:   "all sessions returned placeholder (filtered pool)",
					Attempts: attempt,
				})
				return
			}
			continue
		}

		if opt.Device && len(r.FallbackMethods) == 0 {
			finish(limitOutcome{
				Verdict:  verdictLimit,
				Detail:   "OTP options exhausted",
				Attempts: attempt,
			})
			return
		}

		wait := waitValueFor(r, opt.Method)
		if wait == nil {
			if attempt >= limitAttempts {
				finish(limitOutcome{
					Verdict:  verdictError,
					Detail:   "cooldown data unreadable",
					Attempts: attempt,
				})
				return
			}
			continue
		}
		if *wait < 0 {
			finish(limitOutcome{
				Verdict:  verdictLimit,
				Detail:   "OTP option unavailable",
				Attempts: attempt,
			})
			return
		}
		if *wait > limitThresholdSeconds {
			finish(limitOutcome{
				Verdict:  verdictLimit,
				Wait:     wait,
				Attempts: attempt,
			})
			return
		}

		bestWait = wait
		if attempt >= limitAttempts {
			break
		}
		if *wait > 0 {
			update(attempt, fmt.Sprintf("Waiting cooldown %s", formatWait(*wait)))
			if !b.waitCooldown(ctx, chatID, msgID, number, opt, attempt, *wait) {
				finish(limitOutcome{Verdict: verdictCancelled, Attempts: attempt})
				return
			}
		}
	}

	finish(limitOutcome{
		Verdict:  verdictAvailable,
		Wait:     bestWait,
		Attempts: attempt,
	})
}

func (b *Bot) waitCooldown(ctx context.Context, chatID int64, msgID int, number string, opt limitOption, attempt int, seconds int64) bool {
	remaining := seconds
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for remaining > 0 {
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
			remaining--
			if remaining%2 == 0 || remaining <= 3 {
				_ = b.edit(chatID, msgID, textLimitProgress(
					opt.Label, number, attempt, limitAttempts,
					fmt.Sprintf("Waiting cooldown %s", formatWait(remaining)),
				), cancelKeyboard())
			}
		}
	}
	return true
}

func waitValueFor(r *wa.CheckResult, method string) *int64 {
	if r == nil {
		return nil
	}
	switch method {
	case wa.MethodSMS:
		if r.SMSWait != nil {
			return r.SMSWait
		}
	case wa.MethodVoice:
		if r.VoiceWait != nil {
			return r.VoiceWait
		}
	case wa.MethodFlash:
		if r.FlashWait != nil {
			return r.FlashWait
		}
	case wa.MethodWAOld:
		if r.WaOldWait != nil {
			return r.WaOldWait
		}
	}
	return r.RetryAfter
}

func textLimitResult(number string, opt limitOption, o limitOutcome) string {
	label := "Verification Failed"
	switch o.Verdict {
	case verdictLimit:
		label = "Limit Detected"
	case verdictAvailable:
		label = "Below Limit"
	case verdictBlocked:
		label = "Number Blocked"
	case verdictDisabled:
		label = "Method Disabled"
	case verdictInvalid:
		label = "Invalid Number"
	case verdictCancelled:
		label = "Cancelled"
	}
	total := o.Total
	if total == 0 {
		total = limitAttempts
	}
	lines := []string{
		bold("Limit Check"),
		quote(
			"Number: "+code(number),
			"Method: "+esc(opt.Label),
			"Result: "+bold(label),
		),
	}
	if o.Wait != nil {
		lines = append(lines, fmt.Sprintf("Cooldown: %s", bold(formatWait(*o.Wait))))
	}
	if o.Detail != "" {
		lines = append(lines, "Detail: "+esc(o.Detail))
	}
	lines = append(lines,
		fmt.Sprintf("Request: %s", bold(fmt.Sprintf("%d/%d", o.Attempts, total))),
		fmt.Sprintf("Time: %s", bold(formatElapsed(o.Elapsed))),
	)
	return strings.Join(lines, "\n")
}
