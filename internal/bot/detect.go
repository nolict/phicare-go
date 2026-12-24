package bot

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

func textInvalidNumbers() string {
	return strings.Join([]string{
		bold("Tidak ada nomor valid"),
		divider,
		"Kirim nomor dengan format yang benar. Contoh:",
		code("+628123456789"),
		code("+628123456789, +628987654321"),
	}, "\n")
}

func (b *Bot) handleDetectInput(ctx context.Context, chatID int64, text string) {
	numbers := parseNumbers(text)
	if len(numbers) == 0 {
		b.send(chatID, textInvalidNumbers(), backKeyboard())
		return
	}
	leftover := 0
	if len(numbers) > b.maxBatch {
		leftover = len(numbers) - b.maxBatch
		numbers = numbers[:b.maxBatch]
	}

	opCtx, cleanup, ok := b.beginOperation(ctx, chatID)
	if !ok {
		b.send(chatID, textBusy(), backKeyboard())
		return
	}
	defer cleanup()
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
				row.Err = "dibatalkan"
				rows[i] = row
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
					row.Err = "tidak ada respons"
					if len(out.Attempts) > 0 && out.Attempts[len(out.Attempts)-1].Err != "" {
						row.Err = out.Attempts[len(out.Attempts)-1].Err
					}
				}
			}
			rows[i] = row

			n := int(done.Add(1))
			editMu.Lock()
			if n < len(numbers) && time.Since(lastEdit) >= 2*time.Second && opCtx.Err() == nil {
				lastEdit = time.Now()
				_ = b.edit(chatID, msgID, textDetectProgress(n, len(numbers)), cancelKeyboard())
			}
			editMu.Unlock()
		}(i, number)
	}
	wg.Wait()

	if opCtx.Err() != nil {
		b.editOrSend(chatID, msgID, textCancelled(), backKeyboard())
		return
	}

	final := textDetectResult(rows, b.method, time.Since(started), leftover)
	chunks := splitMessage(final, maxMessageBytes)
	b.editOrSend(chatID, msgID, chunks[0], backKeyboard())
	for _, chunk := range chunks[1:] {
		b.send(chatID, chunk, backKeyboard())
	}
}
