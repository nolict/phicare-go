package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type RequiredChat struct {
	ID         int64
	ChatID     int64
	Title      string
	InviteLink string
	CreatedAt  time.Time
}

func (s *Store) ListRequiredChats(ctx context.Context) ([]RequiredChat, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, chat_id, title, invite_link, created_at FROM required_chats ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RequiredChat
	for rows.Next() {
		var c RequiredChat
		if err := rows.Scan(&c.ID, &c.ChatID, &c.Title, &c.InviteLink, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) CountRequiredChats(ctx context.Context) (int, error) {
	var total int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM required_chats`).Scan(&total)
	return total, err
}

func (s *Store) AddRequiredChat(ctx context.Context, chatID int64, title, inviteLink string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO required_chats (chat_id, title, invite_link)
		VALUES ($1, $2, $3)
		ON CONFLICT (chat_id) DO UPDATE
			SET title = EXCLUDED.title, invite_link = EXCLUDED.invite_link`,
		chatID, title, inviteLink)
	return err
}

func (s *Store) RemoveRequiredChat(ctx context.Context, id int64) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM required_chats WHERE id = $1`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (s *Store) ClearRequiredChats(ctx context.Context) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM required_chats`)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

type LogChat struct {
	ChatID int64
	Title  string
}

func (s *Store) GetLogChat(ctx context.Context) (*LogChat, error) {
	var c LogChat
	err := s.db.QueryRowContext(ctx, `SELECT chat_id, title FROM log_chat LIMIT 1`).Scan(&c.ChatID, &c.Title)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Store) SetLogChat(ctx context.Context, chatID int64, title string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO log_chat (id, chat_id, title)
		VALUES (TRUE, $1, $2)
		ON CONFLICT (id) DO UPDATE SET chat_id = EXCLUDED.chat_id, title = EXCLUDED.title`,
		chatID, title)
	return err
}

func (s *Store) ClearLogChat(ctx context.Context) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM log_chat`)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

type UsageTotals struct {
	Detect int64
	Limit  int64
}

func (s *Store) AddUsage(ctx context.Context, telegramID int64, usageDate string, kind string, amount int) error {
	if amount <= 0 {
		return nil
	}
	detect, limit := 0, 0
	if kind == "limit" {
		limit = amount
	} else {
		detect = amount
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO usage_daily (telegram_id, usage_date, detect_count, limit_count, updated_at)
		VALUES ($1, $2::date, $3, $4, now())
		ON CONFLICT (telegram_id, usage_date) DO UPDATE
			SET detect_count = usage_daily.detect_count + EXCLUDED.detect_count,
			    limit_count = usage_daily.limit_count + EXCLUDED.limit_count,
			    updated_at = now()`,
		telegramID, usageDate, detect, limit)
	return err
}

func (s *Store) GetUserUsage(ctx context.Context, telegramID int64, usageDate string) (UsageTotals, error) {
	var totals UsageTotals
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(detect_count), 0), COALESCE(SUM(limit_count), 0)
		FROM usage_daily WHERE telegram_id = $1`, telegramID).Scan(&totals.Detect, &totals.Limit)
	return totals, err
}

func (s *Store) GetTodayUsage(ctx context.Context, telegramID int64, usageDate string) (UsageTotals, error) {
	var totals UsageTotals
	err := s.db.QueryRowContext(ctx, `
		SELECT detect_count, limit_count FROM usage_daily
		WHERE telegram_id = $1 AND usage_date = $2::date`, telegramID, usageDate).Scan(&totals.Detect, &totals.Limit)
	if errors.Is(err, sql.ErrNoRows) {
		return UsageTotals{}, nil
	}
	return totals, err
}
