package bot

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"github.com/abib/phicare-go/internal/db"
)

func (b *Bot) logError(what string, err error) {
	if err != nil {
		log.Printf("%s: %v", what, err)
	}
}

func (b *Bot) sendActivityLog(user db.User, role Role, action, status string, details []string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	target, err := b.store.GetLogChat(ctx)
	if err != nil {
		b.logError("get log chat", err)
		return
	}
	if target == nil {
		return
	}
	username := "-"
	if user.Username != "" {
		username = "@" + user.Username
	}
	lines := []string{
		fmt.Sprintf("User: %s (%s)", code(fmt.Sprint(user.TelegramID)), esc(username)),
		fmt.Sprintf("Role: %s", esc(role.Label())),
		fmt.Sprintf("Status: %s", esc(status)),
	}
	for _, detail := range details {
		lines = append(lines, esc(detail))
	}
	lines = append(lines, fmt.Sprintf("Date: %s", esc(formatTimeWIB(time.Now()))))
	text := bold(action) + "\n<blockquote>" + strings.Join(lines, "\n") + "</blockquote>"

	msg := tgbotapi.NewMessage(target.ChatID, text)
	msg.ParseMode = tgbotapi.ModeHTML
	if _, err := b.api.Send(msg); err != nil {
		log.Printf("send log to %d failed: %v", target.ChatID, err)
	}
}
