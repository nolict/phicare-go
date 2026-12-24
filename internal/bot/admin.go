package bot

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"github.com/abib/phicare-go/internal/db"
)

var vipDurations = map[string]time.Duration{
	"1h":  time.Hour,
	"6h":  6 * time.Hour,
	"12h": 12 * time.Hour,
	"1d":  24 * time.Hour,
	"3d":  3 * 24 * time.Hour,
	"7d":  7 * 24 * time.Hour,
	"30d": 30 * 24 * time.Hour,
}

func backToKeyboard(text, data string) *tgbotapi.InlineKeyboardMarkup {
	kb := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(tgbotapi.NewInlineKeyboardButtonData(text, data)),
	)
	return &kb
}

func rowsKeyboard(rows ...[]tgbotapi.InlineKeyboardButton) *tgbotapi.InlineKeyboardMarkup {
	kb := tgbotapi.NewInlineKeyboardMarkup(rows...)
	return &kb
}

func (b *Bot) showAdminPanel(ctx context.Context, chatID int64, msgID int, user db.User) {
	role := b.effectiveRole(user)
	if !role.IsAdmin() {
		b.editOrSend(chatID, msgID, textAdminOnly(), backKeyboard())
		return
	}
	counts, err := b.store.CountUsers(ctx)
	if err != nil {
		b.logError("count users", err)
		b.editOrSend(chatID, msgID, textDBError(), backKeyboard())
		return
	}
	lines := []string{
		header("Panel Admin", "Pusat pengelolaan bot"),
		"",
		fmt.Sprintf("Owner: %s", bold(fmt.Sprint(len(b.ownerIDs)))),
		fmt.Sprintf("Admin: %s", bold(fmt.Sprint(counts.Admin))),
		fmt.Sprintf("VIP: %s", bold(fmt.Sprint(counts.VIP))),
		fmt.Sprintf("Member: %s", bold(fmt.Sprint(counts.Member))),
		"",
		"Select a management section.",
	}
	b.editOrSend(chatID, msgID, strings.Join(lines, "\n"), adminPanelKeyboard(role == RoleOwner))
}

func adminPanelKeyboard(isOwner bool) *tgbotapi.InlineKeyboardMarkup {
	rows := [][]tgbotapi.InlineKeyboardButton{
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Users & VIP", "admin:usersmenu"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Access Control", "admin:access"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Proxies", "admin:proxies"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Settings", "admin:settings"),
		),
	}
	if isOwner {
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Administrators", "admin:admins"),
		))
	}
	rows = append(rows, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("Back", "menu:main"),
	))
	return rowsKeyboard(rows...)
}

func (b *Bot) handleAdminCallback(ctx context.Context, chatID int64, msgID int, user db.User, role Role, data string) {
	if !role.IsAdmin() {
		b.editOrSend(chatID, msgID, textAdminOnly(), backKeyboard())
		return
	}
	switch {
	case data == "admin:panel":
		b.setFlow(chatID, flowNone, "")
		b.showAdminPanel(ctx, chatID, msgID, user)
	case data == "admin:usersmenu":
		b.setFlow(chatID, flowNone, "")
		b.editOrSend(chatID, msgID, header("Users & VIP", "Manage users and VIP access"), rowsKeyboard(
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("User List", "admin:users"),
			),
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("VIP Management", "admin:vip"),
			),
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("Back", "admin:panel"),
			),
		))
	case data == "admin:proxies":
		b.setFlow(chatID, flowNone, "")
		b.showProxies(ctx, chatID, msgID, "")
	case data == "admin:proxies:add":
		b.setFlow(chatID, flowProxyAdd, "")
		b.editOrSend(chatID, msgID, strings.Join([]string{
			header("Add Proxy", "Paste proxy URL like in .env"),
			"",
			"One proxy per line.",
			"Example:",
			code("http://user:pass@gate.ghostproxies.net:8080"),
		}, "\n"), backToKeyboard("Back", "admin:proxies"))
	case data == "admin:proxies:remove":
		b.showProxyRemove(ctx, chatID, msgID)
	case strings.HasPrefix(data, "admin:proxies:rm:"):
		id, err := strconv.ParseInt(strings.TrimPrefix(data, "admin:proxies:rm:"), 10, 64)
		if err != nil {
			b.showProxies(ctx, chatID, msgID, "Invalid proxy ID.")
			return
		}
		removed, err := b.store.RemoveProxy(ctx, id)
		if err != nil {
			b.logError("remove proxy", err)
			b.editOrSend(chatID, msgID, textDBError(), backToKeyboard("Back", "admin:proxies"))
			return
		}
		note := fmt.Sprintf("Proxy #%d removed.", id)
		if !removed {
			note = fmt.Sprintf("Proxy #%d not found.", id)
		}
		b.showProxies(ctx, chatID, msgID, note)
	case data == "admin:access":
		b.setFlow(chatID, flowNone, "")
		b.editOrSend(chatID, msgID, header("Access Control", "Required channels and activity logs"), rowsKeyboard(
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("Required Channels", "admin:required"),
			),
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("Log Channel", "admin:log"),
			),
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("Back", "admin:panel"),
			),
		))
	case data == "admin:users":
		b.showAdminUsers(ctx, chatID, msgID)
	case data == "admin:vip":
		b.setFlow(chatID, flowNone, "")
		b.editOrSend(chatID, msgID, header("VIP Management", "Manage user VIP access"), vipMenuKeyboard())
	case data == "admin:vip:add":
		b.setFlow(chatID, flowVIPAdd, "")
		b.editOrSend(chatID, msgID, strings.Join([]string{
			header("Add VIP", "Send the Telegram ID or @username"),
			"",
			"Example: 123456789 or @username",
		}, "\n"), backToKeyboard("Back", "admin:vip"))
	case data == "admin:vip:remove":
		b.setFlow(chatID, flowVIPRevoke, "")
		b.editOrSend(chatID, msgID, strings.Join([]string{
			header("Revoke VIP", "Send the Telegram ID or @username"),
			"",
			"Example: 123456789 or @username",
		}, "\n"), backToKeyboard("Back", "admin:vip"))
	case data == "admin:vip:list":
		b.showVIPList(ctx, chatID, msgID)
	case strings.HasPrefix(data, "admin:vip:apply:"):
		b.applyVIP(ctx, chatID, msgID, data)
	case data == "admin:required":
		b.setFlow(chatID, flowNone, "")
		b.showRequiredChats(ctx, chatID, msgID, "")
	case data == "admin:required:add":
		b.startRequiredAdd(ctx, chatID, msgID)
	case data == "admin:required:remove":
		b.showRequiredRemoveMenu(ctx, chatID, msgID)
	case strings.HasPrefix(data, "admin:required:remove:"):
		id, _ := strconv.ParseInt(strings.TrimPrefix(data, "admin:required:remove:"), 10, 64)
		if _, err := b.store.RemoveRequiredChat(ctx, id); err != nil {
			b.logError("remove required chat", err)
		}
		b.showRequiredChats(ctx, chatID, msgID, "Chat wajib dihapus.")
	case data == "admin:required:clear":
		b.editOrSend(chatID, msgID, strings.Join([]string{
			bold("Remove All Required Channels"),
			divider,
			"This disables the membership gate completely.",
		}, "\n"), confirmKeyboard("required:clear"))
	case data == "confirm:required:clear":
		removed, err := b.store.ClearRequiredChats(ctx)
		if err != nil {
			b.logError("clear required chats", err)
			b.editOrSend(chatID, msgID, textDBError(), backToKeyboard("Back", "admin:required"))
			return
		}
		b.showRequiredChats(ctx, chatID, msgID, fmt.Sprintf("%d required channels removed.", removed))
	case data == "admin:log":
		b.setFlow(chatID, flowNone, "")
		b.showLogPanel(ctx, chatID, msgID, "")
	case data == "admin:log:set":
		b.setFlow(chatID, flowLogChat, "")
		b.editOrSend(chatID, msgID, strings.Join([]string{
			header("Set Log Channel", "Send the destination chat link or ID"),
			"",
			"Example:",
			code("https://t.me/yourchannel"),
			code("@yourchannel"),
			code("-1001234567890"),
			"",
			"The bot must be an administrator in that chat.",
		}, "\n"), backToKeyboard("Back", "admin:log"))
	case data == "admin:log:remove":
		removed, err := b.store.ClearLogChat(ctx)
		if err != nil {
			b.logError("clear log chat", err)
		}
		note := "No log channel yet."
		if removed {
			note = "Log channel removed."
		}
		b.showLogPanel(ctx, chatID, msgID, note)
	case data == "admin:log:test":
		target, err := b.store.GetLogChat(ctx)
		if err != nil {
			b.logError("get log chat", err)
		}
		if target == nil {
			b.showLogPanel(ctx, chatID, msgID, "No log channel yet.")
			return
		}
		b.sendActivityLog(user, role, "Detect Cooldown", "uji", []string{"This is a test log entry from Admin Panel."})
		b.showLogPanel(ctx, chatID, msgID, "Test log sent. Check the log channel.")
	case data == "admin:admins":
		b.showAdmins(ctx, chatID, msgID, role)
	case data == "admin:admins:add":
		if role != RoleOwner {
			b.editOrSend(chatID, msgID, textAdminOnly(), backKeyboard())
			return
		}
		b.setFlow(chatID, flowAdminAdd, "")
		b.editOrSend(chatID, msgID, strings.Join([]string{
			header("Add Admin", "Send the Telegram ID or @username"),
			"",
			"Example: 123456789 or @username",
		}, "\n"), backToKeyboard("Back", "admin:admins"))
	case data == "admin:settings":
		b.setFlow(chatID, flowNone, "")
		b.showSettings(ctx, chatID, msgID, "")
	case data == "admin:settings:batch":
		b.setFlow(chatID, flowNone, "")
		b.showSettingsGroup(ctx, chatID, msgID, true, "")
	case data == "admin:settings:cooldown":
		b.setFlow(chatID, flowNone, "")
		b.showSettingsGroup(ctx, chatID, msgID, false, "")
	case strings.HasPrefix(data, "admin:settings:set:"):
		b.startSettingEdit(ctx, chatID, msgID, strings.TrimPrefix(data, "admin:settings:set:"))
	case data == "admin:admins:revoke":
		if role != RoleOwner {
			b.editOrSend(chatID, msgID, textAdminOnly(), backKeyboard())
			return
		}
		b.setFlow(chatID, flowAdminRevoke, "")
		b.editOrSend(chatID, msgID, strings.Join([]string{
			header("Revoke Admin", "Send the Telegram ID or @username"),
			"",
			"Owner cannot be revoked.",
		}, "\n"), backToKeyboard("Back", "admin:admins"))
	default:
		b.editOrSend(chatID, msgID, textUnknownAction(), backKeyboard())
	}
}

func (b *Bot) showAdminUsers(ctx context.Context, chatID int64, msgID int) {
	users, err := b.store.ListUsers(ctx, 60)
	if err != nil {
		b.logError("list users", err)
		b.editOrSend(chatID, msgID, textDBError(), backKeyboard())
		return
	}
	body := "No users registered yet."
	if len(users) > 0 {
		lines := make([]string, 0, len(users))
		for _, u := range users {
			label := b.effectiveRole(u).Label()
			username := ""
			if u.Username != "" {
				username = " | @" + u.Username
			}
			lines = append(lines, fmt.Sprintf("%d | %s%s", u.TelegramID, label, username))
		}
		body = code(strings.Join(lines, "\n"))
	}
	text := strings.Join([]string{
		header("Registered Users", fmt.Sprintf("%d latest users", len(users))),
		"",
		body,
	}, "\n")
	b.editOrSend(chatID, msgID, text, backToKeyboard("Back", "admin:panel"))
}

func vipMenuKeyboard() *tgbotapi.InlineKeyboardMarkup {
	return rowsKeyboard(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Add VIP", "admin:vip:add"),
			tgbotapi.NewInlineKeyboardButtonData("Revoke VIP", "admin:vip:remove"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("VIP List", "admin:vip:list"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Back", "admin:panel"),
		),
	)
}

func vipDurationKeyboard(telegramID int64) *tgbotapi.InlineKeyboardMarkup {
	durations := []struct {
		label string
		key   string
	}{
		{"1 Hour", "1h"}, {"6 Hours", "6h"},
		{"12 Hours", "12h"}, {"1 Day", "1d"},
		{"3 Days", "3d"}, {"7 Days", "7d"},
		{"30 Days", "30d"},
	}
	var rows [][]tgbotapi.InlineKeyboardButton
	var current []tgbotapi.InlineKeyboardButton
	for i, d := range durations {
		current = append(current, tgbotapi.NewInlineKeyboardButtonData(
			d.label, fmt.Sprintf("admin:vip:apply:%d:%s", telegramID, d.key)))
		if i%2 == 1 {
			rows = append(rows, tgbotapi.NewInlineKeyboardRow(current...))
			current = nil
		}
	}
	if len(current) > 0 {
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(current...))
	}
	rows = append(rows, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("Cancel", "admin:vip"),
	))
	return rowsKeyboard(rows...)
}

func (b *Bot) showVIPList(ctx context.Context, chatID int64, msgID int) {
	users, err := b.store.ListVIPUsers(ctx)
	if err != nil {
		b.logError("list vip", err)
		b.editOrSend(chatID, msgID, textDBError(), backToKeyboard("Back", "admin:vip"))
		return
	}
	body := "No VIP users yet."
	if len(users) > 0 {
		lines := make([]string, 0, len(users))
		for _, u := range users {
			until := "-"
			if u.VIPExpiresAt != nil {
				until = formatTimeWIB(*u.VIPExpiresAt)
			}
			lines = append(lines, fmt.Sprintf("%d | expires %s", u.TelegramID, until))
		}
		body = code(strings.Join(lines, "\n"))
	}
	b.editOrSend(chatID, msgID, strings.Join([]string{
		header("VIP Users", fmt.Sprintf("%d VIP users", len(users))),
		"",
		body,
	}, "\n"), backToKeyboard("Back", "admin:vip"))
}

func (b *Bot) applyVIP(ctx context.Context, chatID int64, msgID int, data string) {
	parts := strings.Split(data, ":")
	if len(parts) < 5 {
		return
	}
	telegramID, err := strconv.ParseInt(parts[3], 10, 64)
	if err != nil {
		return
	}
	duration, ok := vipDurations[parts[4]]
	if !ok {
		return
	}
	u, err := b.store.GrantVIP(ctx, telegramID, duration)
	if err != nil {
		b.logError("grant vip", err)
		b.editOrSend(chatID, msgID, textDBError(), backToKeyboard("Back", "admin:vip"))
		return
	}
	until := "-"
	if u.VIPExpiresAt != nil {
		until = formatTimeWIB(*u.VIPExpiresAt)
	}
	notice := strings.Join([]string{
		bold("VIP Activated"),
		quote(
			"Your VIP access is active until",
			until,
		),
	}, "\n")
	b.send(telegramID, notice, nil)
	b.editOrSend(chatID, msgID, strings.Join([]string{
		header("VIP Granted", "Access has been activated"),
		"",
		fmt.Sprintf("User: %s", code(fmt.Sprint(telegramID))),
		fmt.Sprintf("Expires: %s", esc(until)),
	}, "\n"), backToKeyboard("Back", "admin:vip"))
}

func (b *Bot) handleVIPInput(ctx context.Context, chatID int64, user db.User, text string) {
	flow := b.currentFlow(chatID)
	target, err := b.resolveUserInput(ctx, text)
	if err != nil {
		b.logError("resolve vip user", err)
		b.send(chatID, textDBError(), backToKeyboard("Back", "admin:vip"))
		return
	}
	if target == nil {
		b.setFlow(chatID, flowNone, "")
		b.send(chatID, strings.Join([]string{
			header("User Not Found", "Invalid ID/username, or the user has never started the bot."),
		}, "\n"), backToKeyboard("Back", "admin:vip"))
		return
	}
	if flow == flowVIPRevoke {
		u, err := b.store.RevokeVIP(ctx, target.TelegramID)
		if err != nil {
			b.logError("revoke vip", err)
			b.send(chatID, textDBError(), backToKeyboard("Back", "admin:vip"))
			return
		}
		b.setFlow(chatID, flowNone, "")
		b.send(chatID, strings.Join([]string{
			header("VIP Revoked", "Access has been removed"),
			"",
			fmt.Sprintf("User: %s", code(fmt.Sprint(target.TelegramID))),
			fmt.Sprintf("New role: %s", bold(b.effectiveRole(derefUser(u, *target)).Label())),
		}, "\n"), backToKeyboard("Back", "admin:vip"))
		b.send(target.TelegramID, strings.Join([]string{
			header("VIP Revoked", "Your VIP access has been removed."),
		}, "\n"), nil)
		return
	}
	b.setFlow(chatID, flowNone, "")
	b.send(chatID, strings.Join([]string{
		header("Select VIP Duration", "Choose an activation period"),
		"",
		fmt.Sprintf("User: %s", code(fmt.Sprint(target.TelegramID))),
	}, "\n"), vipDurationKeyboard(target.TelegramID))
}

func derefUser(u *db.User, fallback db.User) db.User {
	if u != nil {
		return *u
	}
	return fallback
}

func (b *Bot) resolveUserInput(ctx context.Context, text string) (*db.User, error) {
	trimmed := strings.TrimSpace(text)
	if id, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		return b.store.GetUser(ctx, id)
	}
	username := strings.TrimPrefix(trimmed, "@")
	if username != "" {
		return b.store.GetUserByUsername(ctx, username)
	}
	return nil, nil
}

func (b *Bot) showRequiredChats(ctx context.Context, chatID int64, msgID int, note string) {
	chats, err := b.store.ListRequiredChats(ctx)
	if err != nil {
		b.logError("list required chats", err)
		b.editOrSend(chatID, msgID, textDBError(), backKeyboard())
		return
	}
	body := "No required channels. Membership gate is disabled."
	if len(chats) > 0 {
		lines := make([]string, 0, len(chats))
		for i, c := range chats {
			lines = append(lines, fmt.Sprintf("%d. %s", i+1, c.Title))
		}
		body = strings.Join(lines, "\n")
	}
	parts := []string{}
	if note != "" {
		parts = append(parts, esc(note), divider)
	}
	parts = append(parts,
		header("Required Channels", "Channels users must join"),
		"",
		fmt.Sprintf("Configured: %s/%d", bold(fmt.Sprint(len(chats))), maxRequiredChats),
		"Users must join every channel before using the bot.",
		"",
		bold("List"),
		body,
	)
	kb := requiredMenuKeyboard(len(chats))
	b.editOrSend(chatID, msgID, strings.Join(parts, "\n"), kb)
}

func requiredMenuKeyboard(count int) *tgbotapi.InlineKeyboardMarkup {
	rows := [][]tgbotapi.InlineKeyboardButton{
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Add", "admin:required:add"),
			tgbotapi.NewInlineKeyboardButtonData("Remove", "admin:required:remove"),
		),
	}
	if count > 0 {
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Remove All", "admin:required:clear"),
		))
	}
	rows = append(rows, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("Back", "admin:panel"),
	))
	return rowsKeyboard(rows...)
}

func (b *Bot) startRequiredAdd(ctx context.Context, chatID int64, msgID int) {
	count, err := b.store.CountRequiredChats(ctx)
	if err != nil {
		b.logError("count required chats", err)
	}
	if count >= maxRequiredChats {
		b.editOrSend(chatID, msgID, strings.Join([]string{
			header("Limit Reached", fmt.Sprintf("Maximum %d channels. Remove one first.", maxRequiredChats)),
		}, "\n"), backToKeyboard("Back", "admin:required"))
		return
	}
	b.setFlow(chatID, flowRequiredLink, "")
	b.editOrSend(chatID, msgID, strings.Join([]string{
		header("Add Required Channel", "Step 1 of 2"),
		"",
		"Send the channel link or chat ID.",
		"Example:",
		code("https://t.me/yourchannel"),
		code("@yourchannel"),
		code("-1001234567890"),
		"",
		"The bot must be an administrator in that chat to read it.",
	}, "\n"), backToKeyboard("Back", "admin:required"))
}

func (b *Bot) showRequiredRemoveMenu(ctx context.Context, chatID int64, msgID int) {
	chats, err := b.store.ListRequiredChats(ctx)
	if err != nil {
		b.logError("list required chats", err)
		b.editOrSend(chatID, msgID, textDBError(), backToKeyboard("Back", "admin:required"))
		return
	}
	if len(chats) == 0 {
		b.showRequiredChats(ctx, chatID, msgID, "No required channels yet.")
		return
	}
	var rows [][]tgbotapi.InlineKeyboardButton
	for _, c := range chats {
		label := c.Title
		if len(label) > 30 {
			label = label[:30]
		}
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData(
				label, fmt.Sprintf("admin:required:remove:%d", c.ID)),
		))
	}
	rows = append(rows, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("Back", "admin:required"),
	))
	b.editOrSend(chatID, msgID, strings.Join([]string{
		header("Remove Required Channel", "Choose a channel to remove."),
	}, "\n"), rowsKeyboard(rows...))
}

func (b *Bot) handleRequiredLinkInput(ctx context.Context, chatID int64, user db.User, text string) {
	if !b.effectiveRole(user).IsAdmin() {
		return
	}
	resolvedID, title, inviteLink, err := b.resolveChatTarget(ctx, text)
	if err != nil {
		b.send(chatID, strings.Join([]string{
			header("Chat Unavailable", err.Error()),
		}, "\n"), backToKeyboard("Back", "admin:required"))
		return
	}
	b.mu.Lock()
	st := b.chat(chatID)
	st.pendingChat.ChatID = resolvedID
	st.pendingChat.Title = title
	st.pendingChat.InviteLink = inviteLink
	st.flow = flowRequiredTitle
	b.mu.Unlock()
	b.send(chatID, strings.Join([]string{
		header("Add Required Channel", "Step 2 of 2"),
		"",
		fmt.Sprintf("Channel: %s", code(title)),
		fmt.Sprintf("Chat ID: %s", code(fmt.Sprint(resolvedID))),
		"",
		"Send a display name for this channel.",
	}, "\n"), backToKeyboard("Back", "admin:required"))
}

func (b *Bot) handleRequiredTitleInput(ctx context.Context, chatID int64, user db.User, text string) {
	if !b.effectiveRole(user).IsAdmin() {
		return
	}
	b.mu.Lock()
	st := b.chat(chatID)
	chatIDValue := st.pendingChat.ChatID
	inviteLink := st.pendingChat.InviteLink
	b.mu.Unlock()
	if chatIDValue == 0 || inviteLink == "" {
		b.setFlow(chatID, flowNone, "")
		b.send(chatID, "Session expired. Restart from Admin Panel.", backToKeyboard("Back", "admin:required"))
		return
	}
	display := strings.TrimSpace(text)
	if display == "" {
		b.send(chatID, "Name cannot be empty.", backToKeyboard("Back", "admin:required"))
		return
	}
	if len(display) > 120 {
		display = display[:120]
	}
	if err := b.store.AddRequiredChat(ctx, chatIDValue, display, inviteLink); err != nil {
		b.logError("add required chat", err)
		b.send(chatID, textDBError(), backToKeyboard("Back", "admin:required"))
		return
	}
	b.setFlow(chatID, flowNone, "")
	b.send(chatID, strings.Join([]string{
		header("Required Channel Added", "Channel is now enforced"),
		"",
		fmt.Sprintf("Name: %s", code(display)),
		fmt.Sprintf("Chat ID: %s", code(fmt.Sprint(chatIDValue))),
	}, "\n"), backToKeyboard("Back", "admin:required"))
}

func (b *Bot) showLogPanel(ctx context.Context, chatID int64, msgID int, note string) {
	current, err := b.store.GetLogChat(ctx)
	if err != nil {
		b.logError("get log chat", err)
		b.editOrSend(chatID, msgID, textDBError(), backKeyboard())
		return
	}
	currentText := "No log channel. Activity logging is disabled."
	if current != nil {
		currentText = fmt.Sprintf("Current: %s (%s)", esc(current.Title), code(fmt.Sprint(current.ChatID)))
	}
	parts := []string{}
	if note != "" {
		parts = append(parts, esc(note), divider)
	}
	parts = append(parts,
		header("Log Channel", "Tujuan salinan aktivitas bot"),
		"",
		currentText,
		"",
		"Setiap detect dan limit yang selesai disalin ke sini.",
	)
	b.editOrSend(chatID, msgID, strings.Join(parts, "\n"), logKeyboard(current != nil))
}

func logKeyboard(configured bool) *tgbotapi.InlineKeyboardMarkup {
	rows := [][]tgbotapi.InlineKeyboardButton{
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Set Log Channel", "admin:log:set"),
		),
	}
	if configured {
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Test", "admin:log:test"),
			tgbotapi.NewInlineKeyboardButtonData("Remove", "admin:log:remove"),
		))
	}
	rows = append(rows, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("Back", "admin:panel"),
	))
	return rowsKeyboard(rows...)
}

func (b *Bot) handleLogChatInput(ctx context.Context, chatID int64, user db.User, text string) {
	if !b.effectiveRole(user).IsAdmin() {
		return
	}
	resolvedID, title, _, err := b.resolveChatTarget(ctx, text)
	if err != nil {
		b.send(chatID, strings.Join([]string{
			header("Chat Unavailable", err.Error()),
		}, "\n"), backToKeyboard("Back", "admin:log"))
		return
	}
	if err := b.store.SetLogChat(ctx, resolvedID, title); err != nil {
		b.logError("set log chat", err)
		b.send(chatID, textDBError(), backToKeyboard("Back", "admin:log"))
		return
	}
	b.setFlow(chatID, flowNone, "")
	b.send(chatID, strings.Join([]string{
		header("Log Channel Set", "Activity logs will be sent here"),
		"",
		fmt.Sprintf("Chat: %s", esc(title)),
		fmt.Sprintf("ID: %s", code(fmt.Sprint(resolvedID))),
	}, "\n"), backToKeyboard("Back", "admin:log"))
}

func (b *Bot) ownerIDsList() []int64 {
	out := make([]int64, 0, len(b.ownerIDs))
	for id := range b.ownerIDs {
		out = append(out, id)
	}
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func (b *Bot) showAdmins(ctx context.Context, chatID int64, msgID int, role Role) {
	ids, err := b.store.ListAdminIDs(ctx)
	if err != nil {
		b.logError("list admins", err)
		b.editOrSend(chatID, msgID, textDBError(), backToKeyboard("Back", "admin:panel"))
		return
	}
	lines := []string{header("Administrators", "Bot admins and owner"), ""}
	if len(ids) == 0 {
		lines = append(lines, "No additional admins in database.")
	} else {
		for _, id := range ids {
			lines = append(lines, code(fmt.Sprint(id)))
		}
	}
	var ownerLines []string
	for _, id := range b.ownerIDsList() {
		ownerLines = append(ownerLines, code(fmt.Sprint(id)))
	}
	lines = append(lines, "", bold("Owner"))
	if len(ownerLines) == 0 {
		lines = append(lines, "(kosong)")
	} else {
		lines = append(lines, strings.Join(ownerLines, "\n"))
	}
	if role == RoleOwner {
		lines = append(lines, "", "Owner cannot be revoked here.")
	}
	var rows [][]tgbotapi.InlineKeyboardButton
	if role == RoleOwner {
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Add Admin", "admin:admins:add"),
			tgbotapi.NewInlineKeyboardButtonData("Revoke Admin", "admin:admins:revoke"),
		))
	}
	rows = append(rows, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("Back", "admin:panel"),
	))
	b.editOrSend(chatID, msgID, strings.Join(lines, "\n"), rowsKeyboard(rows...))
}

func (b *Bot) handleAdminInput(ctx context.Context, chatID int64, user db.User, text string) {
	if b.effectiveRole(user) != RoleOwner {
		return
	}
	flow := b.currentFlow(chatID)
	target, err := b.resolveUserInput(ctx, text)
	if err != nil {
		b.logError("resolve admin target", err)
		b.send(chatID, textDBError(), backToKeyboard("Back", "admin:admins"))
		return
	}
	if target == nil {
		b.setFlow(chatID, flowNone, "")
		b.send(chatID, strings.Join([]string{
			header("User Not Found", "Invalid ID/username, or the user has never started the bot."),
		}, "\n"), backToKeyboard("Back", "admin:admins"))
		return
	}
	if b.ownerIDs[target.TelegramID] {
		b.setFlow(chatID, flowNone, "")
		b.send(chatID, header("Cannot Be Revoked", "This user is the OWNER."), backToKeyboard("Back", "admin:admins"))
		return
	}
	if flow == flowAdminRevoke {
		u, err := b.store.RevokeAdmin(ctx, target.TelegramID)
		if err != nil {
			b.logError("revoke admin", err)
			b.send(chatID, textDBError(), backToKeyboard("Back", "admin:admins"))
			return
		}
		b.setFlow(chatID, flowNone, "")
		newRole := RoleMember
		if u != nil {
			newRole = b.effectiveRole(*u)
		}
		b.send(chatID, strings.Join([]string{
			header("Admin Revoked", "Admin access has been removed"),
			"",
			fmt.Sprintf("ID: %s", code(fmt.Sprint(target.TelegramID))),
			fmt.Sprintf("New role: %s", bold(newRole.Label())),
		}, "\n"), backToKeyboard("Back", "admin:admins"))
		return
	}
	u, err := b.store.GrantAdmin(ctx, target.TelegramID)
	if err != nil {
		b.logError("grant admin", err)
		b.send(chatID, textDBError(), backToKeyboard("Back", "admin:admins"))
		return
	}
	b.setFlow(chatID, flowNone, "")
	b.send(chatID, strings.Join([]string{
		header("Admin Added", "Admin access has been granted"),
		"",
		fmt.Sprintf("ID: %s", code(fmt.Sprint(u.TelegramID))),
		fmt.Sprintf("Role: %s", bold(RoleAdmin.Label())),
	}, "\n"), backToKeyboard("Back", "admin:admins"))
}

func confirmKeyboard(action string) *tgbotapi.InlineKeyboardMarkup {
	return rowsKeyboard(tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("Confirm", "confirm:"+action),
		tgbotapi.NewInlineKeyboardButtonData("Cancel", "admin:required"),
	))
}

type settingField struct {
	Key   string
	Label string
	Unit  string
	Min   int
	Max   int
	Batch bool
}

var settingFieldList = []settingField{
	{"member_batch", "Member Batch Limit", "numbers", 1, 100, true},
	{"vip_batch", "VIP Batch Limit", "numbers", 1, 100, true},
	{"admin_batch", "Admin Batch Limit", "numbers", 1, 100, true},
	{"member_detect_cooldown", "Member Detect Cooldown", "seconds", 0, 3600, false},
	{"member_limit_cooldown", "Member Limit Cooldown", "seconds", 0, 3600, false},
	{"vip_detect_cooldown", "VIP Detect Cooldown", "seconds", 0, 3600, false},
	{"vip_limit_cooldown", "VIP Limit Cooldown", "seconds", 0, 3600, false},
}

func settingFieldByKey(key string) (settingField, bool) {
	for _, f := range settingFieldList {
		if f.Key == key {
			return f, true
		}
	}
	return settingField{}, false
}

func settingsValue(cfg db.Settings, key string) int {
	switch key {
	case "member_batch":
		return cfg.MemberBatch
	case "vip_batch":
		return cfg.VIPBatch
	case "admin_batch":
		return cfg.AdminBatch
	case "member_detect_cooldown":
		return cfg.MemberDetectCooldown
	case "member_limit_cooldown":
		return cfg.MemberLimitCooldown
	case "vip_detect_cooldown":
		return cfg.VIPDetectCooldown
	case "vip_limit_cooldown":
		return cfg.VIPLimitCooldown
	}
	return 0
}

func setSettingsValue(cfg *db.Settings, key string, value int) {
	switch key {
	case "member_batch":
		cfg.MemberBatch = value
	case "vip_batch":
		cfg.VIPBatch = value
	case "admin_batch":
		cfg.AdminBatch = value
	case "member_detect_cooldown":
		cfg.MemberDetectCooldown = value
	case "member_limit_cooldown":
		cfg.MemberLimitCooldown = value
	case "vip_detect_cooldown":
		cfg.VIPDetectCooldown = value
	case "vip_limit_cooldown":
		cfg.VIPLimitCooldown = value
	}
}

func (b *Bot) showSettings(ctx context.Context, chatID int64, msgID int, note string) {
	parts := []string{}
	if note != "" {
		parts = append(parts, esc(note), divider)
	}
	parts = append(parts,
		header("Bot Settings", "Manage batch limits and cooldowns"),
		"",
		"Select a category to edit.",
	)
	rows := rowsKeyboard(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Batch Limits", "admin:settings:batch"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Cooldowns", "admin:settings:cooldown"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("Back", "admin:panel"),
		),
	)
	b.editOrSend(chatID, msgID, strings.Join(parts, "\n"), rows)
}

func settingsGroupFields(batch bool) []settingField {
	var out []settingField
	for _, f := range settingFieldList {
		if f.Batch == batch {
			out = append(out, f)
		}
	}
	return out
}

func (b *Bot) showSettingsGroup(ctx context.Context, chatID int64, msgID int, batch bool, note string) {
	cfg := b.loadSettings(ctx)
	title := "Cooldowns"
	subtitle := "Delay between requests per role"
	if batch {
		title = "Batch Limits"
		subtitle = "Maximum numbers per request per role"
	}
	parts := []string{}
	if note != "" {
		parts = append(parts, esc(note), divider)
	}
	parts = append(parts, header(title, subtitle), "")
	fields := settingsGroupFields(batch)
	for _, f := range fields {
		parts = append(parts, fmt.Sprintf("%s: %s %s", f.Label, bold(fmt.Sprint(settingsValue(cfg, f.Key))), f.Unit))
	}
	var rows [][]tgbotapi.InlineKeyboardButton
	for _, f := range fields {
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData(f.Label, "admin:settings:set:"+f.Key),
		))
	}
	rows = append(rows, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("Back", "admin:settings"),
	))
	b.editOrSend(chatID, msgID, strings.Join(parts, "\n"), rowsKeyboard(rows...))
}

func (b *Bot) startSettingEdit(ctx context.Context, chatID int64, msgID int, key string) {
	field, ok := settingFieldByKey(key)
	if !ok {
		b.showSettings(ctx, chatID, msgID, "Unknown setting.")
		return
	}
	cfg := b.loadSettings(ctx)
	current := settingsValue(cfg, key)
	backData := "admin:settings:cooldown"
	if field.Batch {
		backData = "admin:settings:batch"
	}
	b.mu.Lock()
	st := b.chat(chatID)
	st.pendingKey = key
	st.flow = flowSetting
	b.mu.Unlock()
	b.editOrSend(chatID, msgID, strings.Join([]string{
		header("Edit "+field.Label, fmt.Sprintf("Current value: %d %s", current, field.Unit)),
		"",
		fmt.Sprintf("Send a number from %d to %d.", field.Min, field.Max),
	}, "\n"), backToKeyboard("Cancel", backData))
}

func (b *Bot) handleSettingInput(ctx context.Context, chatID int64, user db.User, text string) {
	if !b.effectiveRole(user).IsAdmin() {
		return
	}
	b.mu.Lock()
	key := b.chat(chatID).pendingKey
	b.mu.Unlock()
	field, ok := settingFieldByKey(key)
	if !ok {
		b.setFlow(chatID, flowNone, "")
		b.showSettings(ctx, chatID, 0, "Session expired.")
		return
	}
	value, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || value < field.Min || value > field.Max {
		backData := "admin:settings:cooldown"
		if field.Batch {
			backData = "admin:settings:batch"
		}
		b.send(chatID, strings.Join([]string{
			header("Invalid Value", fmt.Sprintf("Enter a number from %d to %d.", field.Min, field.Max)),
		}, "\n"), backToKeyboard("Cancel", backData))
		return
	}
	cfg := b.loadSettings(ctx)
	setSettingsValue(&cfg, key, value)
	if err := b.store.SaveSettings(ctx, cfg); err != nil {
		b.logError("save settings", err)
		b.send(chatID, textDBError(), backToKeyboard("Cancel", "admin:settings"))
		return
	}
	b.setFlow(chatID, flowNone, "")
	b.showSettingsGroup(ctx, chatID, 0, field.Batch,
		fmt.Sprintf("%s updated to %d %s.", field.Label, value, field.Unit))
}
