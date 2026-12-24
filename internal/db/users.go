package db

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type StoredRole string

const (
	RoleOwner  StoredRole = "owner"
	RoleAdmin  StoredRole = "admin"
	RoleVIP    StoredRole = "vip"
	RoleMember StoredRole = "member"
)

type User struct {
	TelegramID   int64
	Username     string
	FirstName    string
	Role         StoredRole
	VIPExpiresAt *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var (
		u         User
		username  sql.NullString
		firstName sql.NullString
		role      string
		vipUntil  sql.NullTime
	)
	if err := row.Scan(
		&u.TelegramID, &username, &firstName, &role, &vipUntil,
		&u.CreatedAt, &u.UpdatedAt,
	); err != nil {
		return User{}, err
	}
	u.Username = username.String
	u.FirstName = firstName.String
	u.Role = StoredRole(role)
	if vipUntil.Valid {
		t := vipUntil.Time
		u.VIPExpiresAt = &t
	}
	return u, nil
}

const userColumns = `telegram_id, username, first_name, role, vip_expires_at, created_at, updated_at`

// EnsureUser registers a user on first contact and refreshes profile fields.
func (s *Store) EnsureUser(ctx context.Context, telegramID int64, username, firstName string) (User, bool, error) {
	var (
		u        User
		uname    sql.NullString
		fname    sql.NullString
		roleOut  string
		vipUntil sql.NullTime
		created  bool
	)
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO users (telegram_id, username, first_name, role)
		VALUES ($1, NULLIF($2, ''), NULLIF($3, ''), 'member')
		ON CONFLICT (telegram_id) DO UPDATE
			SET username = EXCLUDED.username,
			    first_name = EXCLUDED.first_name,
			    updated_at = now()
		RETURNING telegram_id, username, first_name, role, vip_expires_at, created_at, updated_at,
		          (xmax = 0) AS created`,
		telegramID, username, firstName,
	).Scan(&u.TelegramID, &uname, &fname, &roleOut, &vipUntil, &u.CreatedAt, &u.UpdatedAt, &created)
	if err != nil {
		return User{}, false, err
	}
	u.Username = uname.String
	u.FirstName = fname.String
	u.Role = StoredRole(roleOut)
	if vipUntil.Valid {
		t := vipUntil.Time
		u.VIPExpiresAt = &t
	}
	return u, created, nil
}

func (s *Store) GetUser(ctx context.Context, telegramID int64) (*User, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE telegram_id = $1`, telegramID)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Store) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT `+userColumns+` FROM users WHERE lower(username) = lower($1) ORDER BY updated_at DESC LIMIT 1`,
		username)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Store) ListUsers(ctx context.Context, limit int) ([]User, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+userColumns+` FROM users ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) ListVIPUsers(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+userColumns+` FROM users WHERE role = 'vip' ORDER BY vip_expires_at DESC NULLS LAST`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) ListOwnerIDs(ctx context.Context) ([]int64, error) {
	return s.listRoleIDs(ctx, string(RoleOwner))
}

func (s *Store) listRoleIDs(ctx context.Context, role string) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT telegram_id FROM users WHERE role = $1 ORDER BY telegram_id`, role)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *Store) ListAdminIDs(ctx context.Context) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT telegram_id FROM users WHERE role = 'admin' ORDER BY telegram_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

type UserCounts struct {
	Owner  int
	Admin  int
	VIP    int
	Member int
}

func (s *Store) CountUsers(ctx context.Context) (UserCounts, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT role, COUNT(*) FROM users GROUP BY role`)
	if err != nil {
		return UserCounts{}, err
	}
	defer rows.Close()
	var counts UserCounts
	for rows.Next() {
		var role string
		var total int
		if err := rows.Scan(&role, &total); err != nil {
			return UserCounts{}, err
		}
		switch StoredRole(role) {
		case RoleOwner:
			counts.Owner = total
		case RoleAdmin:
			counts.Admin = total
		case RoleVIP:
			counts.VIP = total
		case RoleMember:
			counts.Member = total
		}
	}
	return counts, rows.Err()
}

// GrantVIP inserts or extends VIP access. Admin role is preserved.
func (s *Store) GrantVIP(ctx context.Context, telegramID int64, duration time.Duration) (User, error) {
	seconds := int64(duration / time.Second)
	if seconds < 1 {
		seconds = 1
	}
	row := s.db.QueryRowContext(ctx, `
		INSERT INTO users (telegram_id, role, vip_expires_at)
		VALUES ($1, 'vip', now() + ($2::bigint * interval '1 second'))
		ON CONFLICT (telegram_id) DO UPDATE
			SET role = CASE WHEN users.role IN ('owner', 'admin') THEN users.role ELSE 'vip' END,
			    vip_expires_at = GREATEST(COALESCE(users.vip_expires_at, now()), now())
			      + ($2::bigint * interval '1 second'),
			    updated_at = now()
		RETURNING `+userColumns, telegramID, seconds)
	u, err := scanUser(row)
	return u, err
}

func (s *Store) RevokeVIP(ctx context.Context, telegramID int64) (*User, error) {
	row := s.db.QueryRowContext(ctx, `
		UPDATE users
		SET role = CASE WHEN role IN ('owner', 'admin') THEN role ELSE 'member' END,
		    vip_expires_at = NULL,
		    updated_at = now()
		WHERE telegram_id = $1
		RETURNING `+userColumns, telegramID)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Store) GrantAdmin(ctx context.Context, telegramID int64) (User, error) {
	row := s.db.QueryRowContext(ctx, `
		INSERT INTO users (telegram_id, role)
		VALUES ($1, 'admin')
		ON CONFLICT (telegram_id) DO UPDATE
			SET role = CASE WHEN users.role = 'owner' THEN 'owner' ELSE 'admin' END,
			    updated_at = now()
		RETURNING `+userColumns, telegramID)
	u, err := scanUser(row)
	return u, err
}

func (s *Store) RevokeAdmin(ctx context.Context, telegramID int64) (*User, error) {
	row := s.db.QueryRowContext(ctx, `
		UPDATE users
		SET role = CASE
		      WHEN role = 'admin' AND vip_expires_at IS NOT NULL AND vip_expires_at > now() THEN 'vip'
		      ELSE 'member'
		    END,
		    updated_at = now()
		WHERE telegram_id = $1 AND role = 'admin'
		RETURNING `+userColumns, telegramID)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *Store) ExpireLapsedVIP(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE users
		SET role = 'member', vip_expires_at = NULL, updated_at = now()
		WHERE role = 'vip' AND vip_expires_at IS NOT NULL AND vip_expires_at <= now()`)
	return err
}
