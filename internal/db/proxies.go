package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type Proxy struct {
	ID            int64
	URL           string
	FailCount     int
	LastError     string
	DisabledUntil *time.Time
	CreatedAt     time.Time
}

func (p Proxy) CoolingDown() bool {
	return p.DisabledUntil != nil && p.DisabledUntil.After(time.Now())
}

// AddProxy stores a proxy URL. Returns false for duplicates. Re-adding a
// duplicate resets its failure state so a fixed proxy becomes usable again.
func (s *Store) AddProxy(ctx context.Context, rawURL string) (bool, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO proxies (url) VALUES ($1)
		ON CONFLICT (url) DO NOTHING
		RETURNING id`, rawURL).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = s.db.ExecContext(ctx, `
			UPDATE proxies SET
				fail_count = 0,
				last_error = '',
				last_failed_at = NULL,
				disabled_until = NULL
			WHERE url = $1`, rawURL)
		return false, err
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) ListProxies(ctx context.Context) ([]Proxy, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, url, fail_count, last_error, disabled_until, created_at
		FROM proxies ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Proxy
	for rows.Next() {
		var (
			p    Proxy
			last sql.NullTime
		)
		if err := rows.Scan(&p.ID, &p.URL, &p.FailCount, &p.LastError, &last, &p.CreatedAt); err != nil {
			return nil, err
		}
		if last.Valid {
			t := last.Time
			p.DisabledUntil = &t
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) RemoveProxy(ctx context.Context, id int64) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM proxies WHERE id = $1`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// MarkProxyFailure puts a proxy to sleep for cooldown seconds.
func (s *Store) MarkProxyFailure(ctx context.Context, id int64, errMsg string, cooldown time.Duration) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE proxies SET
			fail_count = fail_count + 1,
			last_error = $2,
			last_failed_at = now(),
			disabled_until = now() + ($3 * interval '1 second')
		WHERE id = $1`, id, errMsg, int64(cooldown.Seconds()))
	return err
}

func (s *Store) MarkProxySuccess(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE proxies SET
			fail_count = 0,
			last_error = '',
			last_failed_at = NULL,
			disabled_until = NULL
		WHERE id = $1`, id)
	return err
}
