package bot

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"github.com/abib/phicare-go/internal/db"
	"github.com/abib/phicare-go/internal/wa"
)

const (
	flowNone          = ""
	flowLimitNumber   = "limit_number"
	flowRequiredLink  = "await_required_link"
	flowRequiredTitle = "await_required_title"
	flowLogChat       = "await_log_chat"
	flowVIPAdd        = "await_vip_add"
	flowVIPRevoke     = "await_vip_revoke"
	flowAdminAdd      = "await_admin_add"
	flowAdminRevoke   = "await_admin_revoke"
	flowSetting       = "await_setting_value"
	flowProxyAdd      = "await_proxy_add"

	maxMessageBytes  = 3800
	maxRequiredChats = 5
)

type chatState struct {
	flow     string
	limitKey string
	busy     bool
	cancel   context.CancelFunc

	lastDetect  time.Time
	lastLimit   time.Time
	pendingKey  string
	pendingChat struct {
		ChatID     int64
		Title      string
		InviteLink string
	}
}

type Config struct {
	API      *tgbotapi.BotAPI
	Engine   *wa.Engine
	Store    *db.Store
	Method   string
	Allowed  map[int64]bool
	OwnerIDs []int64
}

type Bot struct {
	api         *tgbotapi.BotAPI
	engine      *wa.Engine
	store       *db.Store
	method      string
	allowed     map[int64]bool
	ownerIDs    map[int64]bool
	sessionBase string
	proxySeq    atomic.Uint64
	checkSem    chan struct{}
	mu          sync.Mutex
	chats       map[int64]*chatState
}

func New(cfg Config) *Bot {
	if cfg.Method == "" {
		cfg.Method = wa.MethodWAOld
	}
	owners := make(map[int64]bool, len(cfg.OwnerIDs))
	for _, id := range cfg.OwnerIDs {
		owners[id] = true
	}
	return &Bot{
		api:         cfg.API,
		engine:      cfg.Engine,
		store:       cfg.Store,
		method:      cfg.Method,
		allowed:     cfg.Allowed,
		ownerIDs:    owners,
		sessionBase: fmt.Sprintf("tg%d", time.Now().UnixNano()),
		checkSem:    make(chan struct{}, 24),
		chats:       make(map[int64]*chatState),
	}
}

const proxyCooldown = 5 * time.Minute

var errNoProxy = errors.New("belum ada proxy aktif — tambahkan lewat Panel Admin > Proxies")

// checkWithProxy runs a check through a healthy stored proxy. When a proxy
// fails (all attempts error), it is put to sleep for proxyCooldown and the
// same number is retried with the next healthy proxy.
func (b *Bot) checkWithProxy(ctx context.Context, number, method string) (*wa.Outcome, error) {
	tried := make(map[int64]bool)
	var lastOut *wa.Outcome
	for {
		p, ok, err := b.pickProxy(ctx, tried)
		if err != nil {
			log.Printf("pick proxy failed: %v", err)
			return nil, err
		}
		if !ok {
			break
		}
		tried[p.ID] = true
		prefix := fmt.Sprintf("%s-%d", b.sessionBase, b.proxySeq.Add(1))
		engine, err := b.engine.WithProxy(p.URL, prefix)
		if err != nil {
			b.markProxyFailure(p.ID, err.Error())
			continue
		}
		out, err := engine.CheckMethod(ctx, number, method)
		if err != nil {
			return nil, err
		}
		if proxyFailure(out) {
			b.markProxyFailure(p.ID, outcomeError(out))
			lastOut = out
			if ctx.Err() != nil {
				return out, nil
			}
			continue
		}
		b.markProxySuccess(p.ID)
		return out, nil
	}
	if lastOut != nil {
		return lastOut, nil
	}
	return nil, errNoProxy
}

func (b *Bot) pickProxy(ctx context.Context, tried map[int64]bool) (db.Proxy, bool, error) {
	proxies, err := b.store.ListProxies(ctx)
	if err != nil {
		return db.Proxy{}, false, err
	}
	now := time.Now()
	candidates := make([]db.Proxy, 0, len(proxies))
	for _, p := range proxies {
		if tried[p.ID] {
			continue
		}
		if p.DisabledUntil != nil && p.DisabledUntil.After(now) {
			continue
		}
		candidates = append(candidates, p)
	}
	if len(candidates) == 0 {
		return db.Proxy{}, false, nil
	}
	idx := int(time.Now().UnixNano() % int64(len(candidates)))
	return candidates[idx], true, nil
}

func proxyFailure(out *wa.Outcome) bool {
	if out == nil || out.Result != nil {
		return false
	}
	if len(out.Attempts) == 0 {
		return true
	}
	for _, a := range out.Attempts {
		if a.Err == "" {
			return false
		}
	}
	return true
}

func outcomeError(out *wa.Outcome) string {
	if out == nil || len(out.Attempts) == 0 {
		return "no response"
	}
	for i := len(out.Attempts) - 1; i >= 0; i-- {
		if out.Attempts[i].Err != "" {
			msg := out.Attempts[i].Err
			if len(msg) > 200 {
				msg = msg[:200]
			}
			return msg
		}
	}
	return "no response"
}

func (b *Bot) markProxyFailure(id int64, reason string) {
	markCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := b.store.MarkProxyFailure(markCtx, id, reason, proxyCooldown); err != nil {
		log.Printf("mark proxy %d failed: %v", id, err)
	}
}

func (b *Bot) markProxySuccess(id int64) {
	markCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := b.store.MarkProxySuccess(markCtx, id); err != nil {
		log.Printf("mark proxy %d success: %v", id, err)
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
	if msg.From == nil {
		return
	}
	user, _, err := b.attachUser(ctx, msg.From)
	if err != nil {
		log.Printf("attach user %d failed: %v", msg.From.ID, err)
		b.send(chatID, textDBError(), nil)
		return
	}
	role := b.effectiveRole(user)
	if b.gateBlocks(ctx, chatID, 0, user, role) {
		return
	}

	text := strings.TrimSpace(msg.Text)
	if msg.IsCommand() {
		b.handleCommand(ctx, msg, user)
		return
	}
	if text == "" {
		b.showMainMenu(ctx, chatID, 0, user)
		return
	}
	b.dispatchText(ctx, chatID, user, text)
}

func (b *Bot) attachUser(ctx context.Context, from *tgbotapi.User) (db.User, bool, error) {
	return b.store.EnsureUser(ctx, from.ID, from.UserName, from.FirstName)
}

func (b *Bot) dispatchText(ctx context.Context, chatID int64, user db.User, text string) {
	switch b.currentFlow(chatID) {
	case flowLimitNumber:
		b.handleLimitInput(ctx, chatID, user, text)
	case flowRequiredLink:
		b.handleRequiredLinkInput(ctx, chatID, user, text)
	case flowRequiredTitle:
		b.handleRequiredTitleInput(ctx, chatID, user, text)
	case flowLogChat:
		b.handleLogChatInput(ctx, chatID, user, text)
	case flowVIPAdd, flowVIPRevoke:
		b.handleVIPInput(ctx, chatID, user, text)
	case flowAdminAdd, flowAdminRevoke:
		b.handleAdminInput(ctx, chatID, user, text)
	case flowSetting:
		b.handleSettingInput(ctx, chatID, user, text)
	case flowProxyAdd:
		b.handleProxyInput(ctx, chatID, user, text)
	default:
		b.handleDetectInput(ctx, chatID, user, text)
	}
}

func (b *Bot) handleCommand(ctx context.Context, msg *tgbotapi.Message, user db.User) {
	chatID := msg.Chat.ID
	role := b.effectiveRole(user)
	switch msg.Command() {
	case "start", "menu":
		b.setFlow(chatID, flowNone, "")
		b.showMainMenu(ctx, chatID, 0, user)
	case "help":
		b.setFlow(chatID, flowNone, "")
		b.send(chatID, textHelp(), backKeyboard())
	case "detect":
		b.setFlow(chatID, flowNone, "")
		b.send(chatID, textDetectPrompt(role, b.batchQuota(ctx, role)), backKeyboard())
	case "limit":
		b.setFlow(chatID, flowNone, "")
		b.send(chatID, textLimitMenu(), limitMenuKeyboard())
	case "account":
		b.setFlow(chatID, flowNone, "")
		b.showAccount(ctx, chatID, 0, user)
	case "admin":
		if !role.IsAdmin() {
			b.send(chatID, textAdminOnly(), backKeyboard())
			return
		}
		b.setFlow(chatID, flowNone, "")
		b.showAdminPanel(ctx, chatID, 0, user)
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
	user, _, err := b.attachUser(ctx, cb.From)
	if err != nil {
		answer("Terjadi kesalahan database.")
		return
	}
	role := b.effectiveRole(user)
	data := cb.Data

	if data == "gate:verify" {
		answer("")
		b.handleGateVerify(ctx, chatID, msgID, user, role)
		return
	}
	if strings.HasPrefix(data, "admin:") || strings.HasPrefix(data, "confirm:") {
		answer("")
		b.handleAdminCallback(ctx, chatID, msgID, user, role, data)
		return
	}
	if b.gateBlocks(ctx, chatID, msgID, user, role) {
		answer("")
		return
	}
	answer("")

	switch {
	case data == "menu:main":
		b.setFlow(chatID, flowNone, "")
		b.showMainMenu(ctx, chatID, msgID, user)
	case data == "menu:detect":
		b.setFlow(chatID, flowNone, "")
		b.editOrSend(chatID, msgID, textDetectPrompt(role, b.batchQuota(ctx, role)), backKeyboard())
	case data == "menu:limit":
		b.setFlow(chatID, flowNone, "")
		b.editOrSend(chatID, msgID, textLimitMenu(), limitMenuKeyboard())
	case data == "menu:account":
		b.setFlow(chatID, flowNone, "")
		b.showAccount(ctx, chatID, msgID, user)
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

func (b *Bot) showMainMenu(ctx context.Context, chatID int64, msgID int, user db.User) {
	info := b.accessInfo(ctx, user)
	b.editOrSend(chatID, msgID, textMainMenu(info), mainMenuKeyboard(info.Role.IsAdmin()))
}

func (b *Bot) showAccount(ctx context.Context, chatID int64, msgID int, user db.User) {
	info := b.accessInfo(ctx, user)
	today := time.Now().In(wibZone).Format("2006-01-02")
	daily, err := b.store.GetTodayUsage(ctx, user.TelegramID, today)
	if err != nil {
		log.Printf("get today usage failed: %v", err)
	}
	lifetime, err := b.store.GetUserUsage(ctx, user.TelegramID, "")
	if err != nil {
		log.Printf("get lifetime usage failed: %v", err)
	}
	b.editOrSend(chatID, msgID, textAccount(user, info, daily, lifetime), backKeyboard())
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

func (b *Bot) cooldownRemaining(chatID int64, kind string, wait time.Duration) time.Duration {
	if wait <= 0 {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.chat(chatID)
	var last time.Time
	if kind == "limit" {
		last = st.lastLimit
	} else {
		last = st.lastDetect
	}
	if last.IsZero() {
		return 0
	}
	remaining := wait - time.Since(last)
	if remaining < 0 {
		return 0
	}
	return remaining
}

func (b *Bot) markCooldown(chatID int64, kind string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.chat(chatID)
	if kind == "limit" {
		st.lastLimit = time.Now()
	} else {
		st.lastDetect = time.Now()
	}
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
