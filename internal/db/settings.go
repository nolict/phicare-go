package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// Settings are editable from the admin panel and stored in PostgreSQL.
type Settings struct {
	MemberBatch          int `json:"member_batch"`
	VIPBatch             int `json:"vip_batch"`
	AdminBatch           int `json:"admin_batch"`
	MemberTotalLimit     int `json:"member_total_limit"`
	VIPTotalLimit        int `json:"vip_total_limit"`
	MemberDetectCooldown int `json:"member_detect_cooldown"`
	MemberLimitCooldown  int `json:"member_limit_cooldown"`
	VIPDetectCooldown    int `json:"vip_detect_cooldown"`
	VIPLimitCooldown     int `json:"vip_limit_cooldown"`
}

const settingsKey = "config"

func DefaultSettings() Settings {
	return Settings{
		MemberBatch:          5,
		VIPBatch:             50,
		AdminBatch:           100,
		MemberTotalLimit:     100,
		VIPTotalLimit:        1000,
		MemberDetectCooldown: 5,
		MemberLimitCooldown:  15,
		VIPDetectCooldown:    3,
		VIPLimitCooldown:     5,
	}
}

func (s Settings) Normalize() Settings {
	clamp := func(v, lo, hi, fallback int) int {
		if v < lo || v > hi {
			if v < lo {
				return lo
			}
			if v > hi {
				return hi
			}
			return fallback
		}
		return v
	}
	s.MemberBatch = clamp(s.MemberBatch, 1, 100, 5)
	s.VIPBatch = clamp(s.VIPBatch, 1, 100, 50)
	s.AdminBatch = clamp(s.AdminBatch, 1, 100, 100)
	s.MemberTotalLimit = clamp(s.MemberTotalLimit, 1, 1000000, 100)
	s.VIPTotalLimit = clamp(s.VIPTotalLimit, 1, 1000000, 1000)
	s.MemberDetectCooldown = clamp(s.MemberDetectCooldown, 0, 3600, 5)
	s.MemberLimitCooldown = clamp(s.MemberLimitCooldown, 0, 3600, 15)
	s.VIPDetectCooldown = clamp(s.VIPDetectCooldown, 0, 3600, 3)
	s.VIPLimitCooldown = clamp(s.VIPLimitCooldown, 0, 3600, 5)
	return s
}

func (s *Store) GetSettings(ctx context.Context) (Settings, error) {
	cfg := DefaultSettings()
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM bot_settings WHERE key = $1`, settingsKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return DefaultSettings(), nil
	}
	return cfg.Normalize(), nil
}

func (s *Store) SaveSettings(ctx context.Context, cfg Settings) error {
	cfg = cfg.Normalize()
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO bot_settings (key, value, updated_at)
		VALUES ($1, $2, now())
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`,
		settingsKey, string(raw))
	return err
}
