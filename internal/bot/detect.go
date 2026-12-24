package bot

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/abib/phicare-go/internal/db"
)

func textInvalidNumbers() string {
	return strings.Join([]string{
		header("Invalid Input", "No valid numbers found"),
		"",
		"Send numbers using a valid format. Example:",
		code("+628123456789"),
		code("+628123456789, +628987654321"),
	}, "\n")
}

func (b *Bot) handleDetectInput(ctx context.Context, chatID int64, user db.User, text string) {
	role := b.effectiveRole(user)
	if remaining := b.cooldownRemaining(chatID, "detect", b.detectCooldown(ctx, role)); remaining > 0 {
		b.send(chatID, textCooldown(remaining), backKeyboard())
		return
	}
	numbers := parseNumbers(text)
	if len(numbers) == 0 {
		b.send(chatID, textInvalidNumbers(), backKeyboard())
		return
	}
	info := b.accessInfo(ctx, user)
	if !info.Unlimited && info.TotalRemaining <= 0 {
		b.send(chatID, textQuotaReached(), backKeyboard())
		return
	}
	quota := info.BatchLimit
	if !info.Unlimited && quota > info.TotalRemaining {
		quota = info.TotalRemaining
	}
	leftover := 0
	var leftoverNumbers []string
	if len(numbers) > quota {
		leftover = len(numbers) - quota
		leftoverNumbers = append(leftoverNumbers, numbers[quota:]...)
		numbers = numbers[:quota]
	}

	opCtx, cleanup, ok := b.beginOperation(ctx, chatID)
	if !ok {
		b.send(chatID, textBusy(), backKeyboard())
		return
	}
	defer cleanup()
	b.markCooldown(chatID, "detect")
	b.setFlow(chatID, flowNone, "")

	msgID, err := b.send(chatID, textDetectProgress(0, len(numbers)), cancelKeyboard())
	if err != nil {
		return
	}

	started := time.Now()
	rows := make([]detectRow, len(numbers))
	var wg sync.WaitGroup
	var done atomic.Int32
	var editMu sync.Mutex
	lastEdit := time.Now()

	for i, number := range numbers {
		wg.Add(1)
		go func(i int, number string) {
			defer wg.Done()
			row := detectRow{Number: number}
			select {
			case b.checkSem <- struct{}{}:
			case <-opCtx.Done():
				row.Err = "cancelled"
				editMu.Lock()
				rows[i] = row
				done.Add(1)
				editMu.Unlock()
				return
			}
			defer func() { <-b.checkSem }()

			checkStarted := time.Now()
			checkCtx, cancel := context.WithTimeout(opCtx, 2*time.Minute)
			out, err := b.engine.Check(checkCtx, number)
			cancel()
			row.Elapsed = time.Since(checkStarted)
			if err != nil {
				row.Err = err.Error()
			} else {
				row.Result = out.Result
				row.Tries = len(out.Attempts)
				if out.Result == nil {
					row.Err = "no response"
					if len(out.Attempts) > 0 && out.Attempts[len(out.Attempts)-1].Err != "" {
						row.Err = out.Attempts[len(out.Attempts)-1].Err
					}
				}
			}

			editMu.Lock()
			rows[i] = row
			n := int(done.Add(1))
			if n < len(numbers) && time.Since(lastEdit) >= 700*time.Millisecond && opCtx.Err() == nil {
				lastEdit = time.Now()
				snapshot := append([]detectRow(nil), rows...)
				_ = b.edit(chatID, msgID, textDetectLive(snapshot, n, len(numbers), b.method), cancelKeyboard())
			}
			editMu.Unlock()
		}(i, number)
	}
	wg.Wait()

	elapsed := time.Since(started)
	cancelled := opCtx.Err() != nil
	if cancelled {
		b.editOrSend(chatID, msgID, textCancelled(), backKeyboard())
	} else {
		final := textDetectResult(rows, b.method, elapsed, leftover)
		chunks := splitMessage(final, maxMessageBytes)
		b.editOrSend(chatID, msgID, chunks[0], backKeyboard())
		for _, chunk := range chunks[1:] {
			b.send(chatID, chunk, backKeyboard())
		}
	}

	if err := b.store.AddUsage(context.Background(), user.TelegramID, todayWIB(), "detect", len(rows)); err != nil {
		b.logError("add detect usage", err)
	}
	status := "completed"
	if cancelled {
		status = "cancelled"
	}
	b.logDetect(user, role, rows, elapsed, leftover, status)
	if !cancelled {
		failed := detectRetryNumbers(rows, leftoverNumbers)
		if len(failed) > 0 {
			for _, chunk := range splitRetryNumbers(failed, 60) {
				b.send(chatID, textRetryList(chunk), backKeyboard())
			}
		}
	}
}

func detectRetryNumbers(rows []detectRow, leftover []string) []string {
	var out []string
	for _, row := range rows {
		if row.Number != "" && detectSectionOf(row) == sectionFailed {
			out = append(out, row.Number)
		}
	}
	out = append(out, leftover...)
	return out
}

func splitRetryNumbers(numbers []string, size int) [][]string {
	if size < 1 {
		size = 60
	}
	var out [][]string
	for len(numbers) > 0 {
		n := size
		if len(numbers) < n {
			n = len(numbers)
		}
		out = append(out, numbers[:n])
		numbers = numbers[n:]
	}
	return out
}

func (b *Bot) logDetect(user db.User, role Role, rows []detectRow, elapsed time.Duration, leftover int, status string) {
	counts := map[detectSection]int{}
	for _, row := range rows {
		counts[detectSectionOf(row)]++
	}
	details := []string{
		fmt.Sprintf("Numbers: %d", len(rows)),
		fmt.Sprintf("Ready OTP: %d", counts[sectionReady]),
		fmt.Sprintf("Cooldown: %d", counts[sectionCooldown]),
		fmt.Sprintf("Blocked: %d", counts[sectionBlocked]),
		fmt.Sprintf("Unregistered: %d", counts[sectionUnregistered]),
		fmt.Sprintf("Failed: %d", counts[sectionFailed]),
		fmt.Sprintf("Time: %s", formatElapsed(elapsed)),
	}
	if leftover > 0 {
		details = append(details, fmt.Sprintf("Pending (over quota): %d", leftover))
	}
	b.sendActivityLog(user, role, "Detect Cooldown", status, details)
}
