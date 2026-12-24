package bot

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"github.com/abib/phicare-go/internal/db"
	"github.com/abib/phicare-go/internal/proxy"
)

func maskProxy(raw string) string {
	return proxy.Mask(raw)
}

func proxyState(p db.Proxy) string {
	if p.CoolingDown() {
		return fmt.Sprintf("cooling down until %s", p.DisabledUntil.In(wibZone).Format("15:04 WIB"))
	}
	return "active"
}

func (b *Bot) showProxies(ctx context.Context, chatID int64, msgID int, note string) {
	proxies, err := b.store.ListProxies(ctx)
	if err != nil {
		b.logError("list proxies", err)
		b.editOrSend(chatID, msgID, textDBError(), backToKeyboard("Back", "admin:panel"))
		return
	}
	fallback := "Not Configured"
	if strings.TrimSpace(b.proxyURL) != "" {
		fallback = "Configured"
	}
	var parts []string
	if note != "" {
		parts = append(parts, esc(note), divider)
	}
	parts = append(parts,
		header("Proxies", "Proxy gateways used for checks"),
		"",
		quote(
			fmt.Sprintf("Stored Proxies: %s", bold(fmt.Sprint(len(proxies)))),
			fmt.Sprintf("Fallback Proxy: %s", bold(fallback)),
		),
	)
	if len(proxies) > 0 {
		parts = append(parts, "", bold("Proxy List"))
		limit := len(proxies)
		if limit > 15 {
			limit = 15
		}
		for _, p := range proxies[:limit] {
			parts = append(parts, fmt.Sprintf("• %s — %s · %s", code("#"+strconv.FormatInt(p.ID, 10)), code(maskProxy(p.URL)), esc(proxyState(p))))
		}
		if len(proxies) > limit {
			parts = append(parts, fmt.Sprintf("... and %d more", len(proxies)-limit))
		}
	}
	rows := [][]tgbotapi.InlineKeyboardButton{
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Add Proxy", "admin:proxies:add"),
		),
	}
	if len(proxies) > 0 {
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Remove Proxy", "admin:proxies:remove"),
		))
	}
	rows = append(rows, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("Back", "admin:panel"),
	))
	b.editOrSend(chatID, msgID, strings.Join(parts, "\n"), rowsKeyboard(rows...))
}

func (b *Bot) showProxyRemove(ctx context.Context, chatID int64, msgID int) {
	proxies, err := b.store.ListProxies(ctx)
	if err != nil {
		b.logError("list proxies", err)
		b.editOrSend(chatID, msgID, textDBError(), backToKeyboard("Back", "admin:proxies"))
		return
	}
	if len(proxies) == 0 {
		b.showProxies(ctx, chatID, msgID, "No proxy stored.")
		return
	}
	var lines []string
	lines = append(lines, header("Remove Proxy", "Select a proxy to remove"), "")
	var rows [][]tgbotapi.InlineKeyboardButton
	for _, p := range proxies {
		lines = append(lines, fmt.Sprintf("• %s — %s · %s", code("#"+strconv.FormatInt(p.ID, 10)), code(maskProxy(p.URL)), esc(proxyState(p))))
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Remove #"+strconv.FormatInt(p.ID, 10), "admin:proxies:rm:"+strconv.FormatInt(p.ID, 10)),
		))
	}
	rows = append(rows, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("Back", "admin:proxies"),
	))
	b.editOrSend(chatID, msgID, strings.Join(lines, "\n"), rowsKeyboard(rows...))
}

func (b *Bot) handleProxyInput(ctx context.Context, chatID int64, user db.User, text string) {
	if !b.effectiveRole(user).IsAdmin() {
		return
	}
	added, duplicate, invalid := 0, 0, 0
	for _, line := range strings.Split(text, "\n") {
		raw := strings.TrimSpace(line)
		if raw == "" {
			continue
		}
		if _, err := proxy.Parse(raw); err != nil {
			invalid++
			continue
		}
		inserted, err := b.store.AddProxy(ctx, raw)
		if err != nil {
			b.logError("add proxy", err)
			invalid++
			continue
		}
		if inserted {
			added++
		} else {
			duplicate++
		}
	}
	b.setFlow(chatID, flowNone, "")
	note := fmt.Sprintf("Added: %d · Duplicate: %d · Invalid: %d", added, duplicate, invalid)
	b.showProxies(ctx, chatID, 0, note)
}
