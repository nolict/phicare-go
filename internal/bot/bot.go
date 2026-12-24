package bot

import (
	"context"
	"log"
	"strings"
	"sync"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"github.com/abib/phicare-go/internal/wa"
)

const (
	flowNone        = ""
	flowLimitNumber = "limit_number"

	maxMessageBytes = 3800
)

type chatState struct {
	flow     string
	limitKey string
	busy     bool
	cancel   context.CancelFunc
}

type Bot struct {
	api      *tgbotapi.BotAPI
	engine   *wa.Engine
	method   string
	allowed  map[int64]bool
	maxBatch int
	checkSem chan struct{}
	mu       sync.Mutex
	chats    map[int64]*chatState
}

func New(api *tgbotapi.BotAPI, engine *wa.Engine, method string, allowed map[int64]bool, maxBatch int) *Bot {
	if method == "" {
		method = wa.MethodWAOld
	}
	if maxBatch < 1 {
		maxBatch = 50
	}
	if maxBatch > 100 {
		maxBatch = 100
	}
	return &Bot{
		api:      api,
		engine:   engine,
		method:   method,
		allowed:  allowed,
		maxBatch: maxBatch,
		checkSem: make(chan struct{}, 24),
		chats:    make(map[int64]*chatState),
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
			switch {
			case update.Message != nil && update.Message.Chat != nil:
				msg := update.Message
				wg.Add(1)
				go func() {
					defer wg.Done()
					b.handleMessage(ctx, msg)
				}()
			case update.CallbackQuery != nil:
				cb := update.CallbackQuery
				wg.Add(1)
				go func() {
					defer wg.Done()
					b.handleCallback(ctx, cb)
				}()
			}
		}
	}
}

func (b *Bot) handleMessage(ctx context.Context, msg *tgbotapi.Message) {
	chatID := msg.Chat.ID
	if !b.chatAllowed(chatID) {
		b.send(chatID, textDenied(), nil)
		return
	}

	text := strings.TrimSpace(msg.Text)
	if msg.IsCommand() {
		b.handleCommand(msg, text)
		return
	}
	if text == "" {
		b.send(chatID, textDetectPrompt(), backKeyboard())
		return
	}

	if b.currentFlow(chatID) == flowLimitNumber {
		b.handleLimitInput(ctx, chatID, text)
		return
	}
	b.handleDetectInput(ctx, chatID, text)
}

func (b *Bot) handleCommand(msg *tgbotapi.Message, text string) {
	chatID := msg.Chat.ID
	switch msg.Command() {
	case "start", "menu":
		b.setFlow(chatID, flowNone, "")
		b.send(chatID, textMainMenu(), mainMenuKeyboard())
	case "help":
		b.setFlow(chatID, flowNone, "")
		b.send(chatID, textHelp(), backKeyboard())
	case "detect":
		b.setFlow(chatID, flowNone, "")
		b.send(chatID, textDetectPrompt(), backKeyboard())
	case "limit":
		b.setFlow(chatID, flowNone, "")
		b.send(chatID, textLimitMenu(), limitMenuKeyboard())
	case "cancel", "batal":
		b.setFlow(chatID, flowNone, "")
		b.send(chatID, textCancelled(), backKeyboard())
	default:
		b.send(chatID, textHelp(), backKeyboard())
	}
}

func (b *Bot) handleCallback(ctx context.Context, cb *tgbotapi.CallbackQuery) {
	chatID := cb.From.ID
	msgID := 0
	if cb.Message != nil {
		chatID = cb.Message.Chat.ID
		msgID = cb.Message.MessageID
	}
	answer := func(text string) {
		_, _ = b.api.Request(tgbotapi.NewCallback(cb.ID, text))
	}
	if !b.chatAllowed(chatID) {
		answer("Chat ini tidak diizinkan memakai bot.")
		return
	}
	answer("")

	data := cb.Data
	switch {
	case data == "menu:main":
		b.setFlow(chatID, flowNone, "")
		b.editOrSend(chatID, msgID, textMainMenu(), mainMenuKeyboard())
	case data == "menu:detect":
		b.setFlow(chatID, flowNone, "")
		b.editOrSend(chatID, msgID, textDetectPrompt(), backKeyboard())
	case data == "menu:limit":
		b.setFlow(chatID, flowNone, "")
		b.editOrSend(chatID, msgID, textLimitMenu(), limitMenuKeyboard())
	case data == "menu:help":
		b.setFlow(chatID, flowNone, "")
		b.editOrSend(chatID, msgID, textHelp(), backKeyboard())
	case strings.HasPrefix(data, "limit:"):
		key := strings.TrimPrefix(data, "limit:")
		if _, ok := limitOptionByKey(key); !ok {
			b.editOrSend(chatID, msgID, textUnknownAction(), backKeyboard())
			return
		}
		b.setFlow(chatID, flowLimitNumber, key)
		b.editOrSend(chatID, msgID, textLimitPrompt(key), backKeyboard())
	case data == "cancel:op":
		b.cancelOperation(chatID)
	default:
		b.editOrSend(chatID, msgID, textUnknownAction(), backKeyboard())
	}
}

func (b *Bot) chatAllowed(chatID int64) bool {
	if len(b.allowed) == 0 {
		return true
	}
	return b.allowed[chatID]
}

func (b *Bot) chat(chatID int64) *chatState {
	st := b.chats[chatID]
	if st == nil {
		st = &chatState{}
		b.chats[chatID] = st
	}
	return st
}

func (b *Bot) currentFlow(chatID int64) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.chat(chatID).flow
}

func (b *Bot) limitKey(chatID int64) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.chat(chatID).limitKey
}

func (b *Bot) setFlow(chatID int64, flow, limitKey string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.chat(chatID)
	st.flow = flow
	st.limitKey = limitKey
}

// beginOperation rejects overlapping work from the same chat. cleanup must be
// called when the operation finishes.
func (b *Bot) beginOperation(parent context.Context, chatID int64) (context.Context, func(), bool) {
	b.mu.Lock()
	st := b.chat(chatID)
	if st.busy {
		b.mu.Unlock()
		return nil, nil, false
	}
	ctx, cancel := context.WithCancel(parent)
	st.busy = true
	st.cancel = cancel
	b.mu.Unlock()

	cleanup := func() {
		b.mu.Lock()
		st.busy = false
		st.cancel = nil
		b.mu.Unlock()
		cancel()
	}
	return ctx, cleanup, true
}

func (b *Bot) cancelOperation(chatID int64) {
	b.mu.Lock()
	cancel := b.chat(chatID).cancel
	b.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (b *Bot) send(chatID int64, text string, kb *tgbotapi.InlineKeyboardMarkup) (int, error) {
	msg := tgbotapi.NewMessage(chatID, text)
	msg.ParseMode = tgbotapi.ModeHTML
	if kb != nil {
		msg.ReplyMarkup = kb
	}
	sent, err := b.api.Send(msg)
	if err != nil {
		log.Printf("send message to %d failed: %v", chatID, err)
		return 0, err
	}
	return sent.MessageID, nil
}

func (b *Bot) edit(chatID int64, messageID int, text string, kb *tgbotapi.InlineKeyboardMarkup) error {
	if messageID == 0 {
		_, err := b.send(chatID, text, kb)
		return err
	}
	edit := tgbotapi.NewEditMessageText(chatID, messageID, text)
	edit.ParseMode = tgbotapi.ModeHTML
	if kb != nil {
		edit.ReplyMarkup = kb
	}
	_, err := b.api.Send(edit)
	return err
}

func (b *Bot) editOrSend(chatID int64, messageID int, text string, kb *tgbotapi.InlineKeyboardMarkup) {
	if err := b.edit(chatID, messageID, text, kb); err != nil && messageID != 0 {
		b.send(chatID, text, kb)
	}
}

// sendLong splits long HTML output into Telegram-sized messages.
func (b *Bot) sendLong(chatID int64, text string, kb *tgbotapi.InlineKeyboardMarkup) {
	chunks := splitMessage(text, maxMessageBytes)
	for i, chunk := range chunks {
		var markup *tgbotapi.InlineKeyboardMarkup
		if i == len(chunks)-1 {
			markup = kb
		}
		b.send(chatID, chunk, markup)
	}
}

func splitMessage(text string, limit int) []string {
	if len(text) <= limit {
		return []string{text}
	}
	var chunks []string
	var current strings.Builder
	for _, line := range strings.Split(text, "\n") {
		addition := line + "\n"
		if current.Len()+len(addition) > limit && current.Len() > 0 {
			chunks = append(chunks, strings.TrimRight(current.String(), "\n"))
			current.Reset()
		}
		if len(addition) > limit {
			for len(line) > limit {
				cut := limit
				for cut > 0 && (line[cut]&0xC0) == 0x80 {
					cut--
				}
				if cut == 0 {
					cut = limit
				}
				chunks = append(chunks, line[:cut])
				line = line[cut:]
			}
			if line != "" {
				current.WriteString(line)
				current.WriteString("\n")
			}
			continue
		}
		current.WriteString(addition)
	}
	if current.Len() > 0 {
		chunks = append(chunks, strings.TrimRight(current.String(), "\n"))
	}
	return chunks
}
