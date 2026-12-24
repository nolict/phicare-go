package bot

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"github.com/abib/phicare-go/internal/db"
)

type gateItem struct {
	Chat   db.RequiredChat
	Joined bool
}

func (b *Bot) membershipJoined(ctx context.Context, chatID, userID int64) bool {
	cfg := tgbotapi.GetChatMemberConfig{
		ChatConfigWithUser: tgbotapi.ChatConfigWithUser{
			ChatID: chatID,
			UserID: userID,
		},
	}
	member, err := b.api.GetChatMember(cfg)
	if err != nil {
		return false
	}
	switch member.Status {
	case "creator", "administrator", "member", "restricted":
		return true
	default:
		return false
	}
}

func (b *Bot) checkGate(ctx context.Context, userID int64) ([]gateItem, bool, error) {
	chats, err := b.store.ListRequiredChats(ctx)
	if err != nil {
		return nil, false, err
	}
	if len(chats) == 0 {
		return nil, false, nil
	}
	items := make([]gateItem, 0, len(chats))
	allJoined := true
	for _, chat := range chats {
		joined := b.membershipJoined(ctx, chat.ChatID, userID)
		if !joined {
			allJoined = false
		}
		items = append(items, gateItem{Chat: chat, Joined: joined})
	}
	return items, !allJoined, nil
}

func (b *Bot) gateBlocks(ctx context.Context, chatID int64, msgID int, user db.User, role Role) bool {
	if role.IsAdmin() {
		return false
	}
	items, blocked, err := b.checkGate(ctx, user.TelegramID)
	if err != nil {
		b.logError("check gate", err)
		return false
	}
	if !blocked {
		return false
	}
	b.editOrSend(chatID, msgID, textGate(items), gateKeyboard(items))
	return true
}

func (b *Bot) handleGateVerify(ctx context.Context, chatID int64, msgID int, user db.User, role Role) {
	if role.IsAdmin() {
		b.showMainMenu(ctx, chatID, msgID, user)
		return
	}
	items, blocked, err := b.checkGate(ctx, user.TelegramID)
	if err != nil {
		b.logError("verify gate", err)
		b.send(chatID, textDBError(), backKeyboard())
		return
	}
	if blocked {
		b.editOrSend(chatID, msgID, textGate(items), gateKeyboard(items))
		return
	}
	// Clear the gate message and show the main menu.
	if msgID != 0 {
		del := tgbotapi.NewDeleteMessage(chatID, msgID)
		_, _ = b.api.Request(del)
	}
	b.showMainMenu(ctx, chatID, 0, user)
}

func textGate(items []gateItem) string {
	pending := 0
	var chatLines []string
	for _, item := range items {
		status := "Pending"
		if item.Joined {
			status = "Joined"
		} else {
			pending++
		}
		chatLines = append(chatLines, fmt.Sprintf("• %s — %s", esc(item.Chat.Title), status))
	}
	lines := []string{
		bold("Access Required"),
		quote(
			"Join the required channels to continue",
			fmt.Sprintf("Required: %d", len(items)),
			fmt.Sprintf("Pending: %d", pending),
		),
		"",
		bold("Channels"),
	}
	lines = append(lines, chatLines...)
	lines = append(lines, "", "After joining all channels, press "+bold("Verify")+".")
	return strings.Join(lines, "\n")
}

func gateKeyboard(items []gateItem) *tgbotapi.InlineKeyboardMarkup {
	var rows [][]tgbotapi.InlineKeyboardButton
	for _, item := range items {
		if item.Joined {
			continue
		}
		label := "Join — " + item.Chat.Title
		if len(label) > 60 {
			label = label[:60]
		}
		if strings.HasPrefix(item.Chat.InviteLink, "http") {
			rows = append(rows, tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonURL(label, item.Chat.InviteLink),
			))
		}
	}
	rows = append(rows, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("Verify", "gate:verify"),
	))
	kb := tgbotapi.NewInlineKeyboardMarkup(rows...)
	return &kb
}

type chatTarget struct {
	ID       int64
	HasID    bool
	Username string
	Link     string
}

// parseChatTarget accepts numeric chat IDs, @username, t.me/username,
// t.me/c/<id>/<msg>, and public t.me invite links.
func parseChatTarget(raw string) (chatTarget, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return chatTarget{}, fmt.Errorf("chat link or ID is empty")
	}
	if id, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		return chatTarget{ID: id, HasID: true}, nil
	}
	if strings.HasPrefix(trimmed, "@") && len(trimmed) > 1 {
		return chatTarget{Username: strings.TrimPrefix(trimmed, "@")}, nil
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		if !strings.Contains(trimmed, "t.me/") {
			return chatTarget{}, fmt.Errorf("only t.me links are supported")
		}
		path := trimmed
		if idx := strings.Index(path, "t.me/"); idx >= 0 {
			path = path[idx+len("t.me/"):]
		}
		path = strings.Trim(path, "/")
		if strings.HasPrefix(path, "c/") {
			parts := strings.Split(path, "/")
			if len(parts) >= 2 {
				if channelID, err := strconv.ParseInt(parts[1], 10, 64); err == nil {
					return chatTarget{ID: -1000000000000 - channelID, HasID: true, Link: trimmed}, nil
				}
			}
		}
		if strings.HasPrefix(path, "+") || strings.HasPrefix(path, "joinchat/") {
			return chatTarget{}, fmt.Errorf("private invite links cannot be read; use @username or chat ID (-100...)")
		}
		if path != "" {
			return chatTarget{Username: path, Link: trimmed}, nil
		}
	}
	return chatTarget{}, fmt.Errorf("unrecognized format; send @username, https://t.me/username, or chat ID")
}

func (b *Bot) resolveChatTarget(ctx context.Context, raw string) (chatID int64, title, inviteLink string, err error) {
	target, err := parseChatTarget(raw)
	if err != nil {
		return 0, "", "", err
	}
	cfg := tgbotapi.ChatInfoConfig{}
	if target.HasID {
		cfg.ChatID = target.ID
	} else {
		cfg.SuperGroupUsername = "@" + target.Username
	}
	chat, err := b.api.GetChat(cfg)
	if err != nil {
		return 0, "", "", fmt.Errorf("the bot cannot read this chat; make sure it is a member or administrator")
	}
	title = chat.Title
	if title == "" {
		if chat.UserName != "" {
			title = "@" + chat.UserName
		} else {
			title = fmt.Sprintf("Channel %d", chat.ID)
		}
	}
	inviteLink = target.Link
	if inviteLink == "" {
		if target.Username != "" {
			inviteLink = "https://t.me/" + target.Username
		} else if chat.UserName != "" {
			inviteLink = "https://t.me/" + chat.UserName
		} else if strings.HasPrefix(fmt.Sprint(chat.ID), "-100") {
			idText := strings.TrimPrefix(fmt.Sprint(chat.ID), "-100")
			inviteLink = "https://t.me/c/" + idText
		}
	}
	return chat.ID, title, inviteLink, nil
}
