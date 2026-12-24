package bot

import (
	"context"
	"time"

	"github.com/abib/phicare-go/internal/db"
)

type Role string

const (
	RoleOwner  Role = "owner"
	RoleAdmin  Role = "admin"
	RoleVIP    Role = "vip"
	RoleMember Role = "member"
)

func (r Role) Label() string {
	switch r {
	case RoleOwner:
		return "Owner"
	case RoleAdmin:
		return "Admin"
	case RoleVIP:
		return "VIP"
	default:
		return "Member"
	}
}

func (r Role) IsAdmin() bool {
	return r == RoleOwner || r == RoleAdmin
}

func (b *Bot) effectiveRole(u db.User) Role {
	if b.ownerIDs[u.TelegramID] {
		return RoleOwner
	}
	switch u.Role {
	case db.RoleOwner:
		return RoleOwner
	case db.RoleAdmin:
		return RoleAdmin
	case db.RoleVIP:
		if u.VIPExpiresAt != nil && u.VIPExpiresAt.After(time.Now()) {
			return RoleVIP
		}
	}
	return RoleMember
}

func (b *Bot) loadSettings(ctx context.Context) db.Settings {
	cfg, err := b.store.GetSettings(ctx)
	if err != nil {
		b.logError("get settings", err)
		return db.DefaultSettings()
	}
	return cfg
}

func (b *Bot) batchQuota(ctx context.Context, role Role) int {
	cfg := b.loadSettings(ctx)
	switch role {
	case RoleOwner, RoleAdmin:
		return cfg.AdminBatch
	case RoleVIP:
		return cfg.VIPBatch
	default:
		return cfg.MemberBatch
	}
}

type accessInfo struct {
	Role           Role
	BatchLimit     int
	TotalRemaining int
	Unlimited      bool
	Cooldown       time.Duration
	ActiveUntil    string
}

// accessInfo resolves quota, cooldown, and active period shown on menu screens.
func (b *Bot) accessInfo(ctx context.Context, user db.User) accessInfo {
	role := b.effectiveRole(user)
	cfg := b.loadSettings(ctx)
	info := accessInfo{
		Role:        role,
		ActiveUntil: "Unlimited",
		Unlimited:   role.IsAdmin(),
	}
	switch role {
	case RoleOwner, RoleAdmin:
		info.BatchLimit = cfg.AdminBatch
		info.Cooldown = 0
	default:
		if role == RoleVIP {
			info.BatchLimit = cfg.VIPBatch
			info.Cooldown = time.Duration(cfg.VIPDetectCooldown) * time.Second
			if user.VIPExpiresAt != nil {
				info.ActiveUntil = formatTimeWIB(*user.VIPExpiresAt)
			} else {
				info.ActiveUntil = "-"
			}
		} else {
			info.BatchLimit = cfg.MemberBatch
			info.Cooldown = time.Duration(cfg.MemberDetectCooldown) * time.Second
			info.ActiveUntil = "-"
		}
		used, err := b.store.GetUserUsage(ctx, user.TelegramID, "")
		if err != nil {
			b.logError("get user usage", err)
			info.TotalRemaining = 0
		} else {
			limit := cfg.MemberTotalLimit
			if role == RoleVIP {
				limit = cfg.VIPTotalLimit
			}
			remaining := limit - int(used.Detect+used.Limit)
			if remaining < 0 {
				remaining = 0
			}
			info.TotalRemaining = remaining
		}
	}
	return info
}

func (b *Bot) detectCooldown(ctx context.Context, role Role) time.Duration {
	cfg := b.loadSettings(ctx)
	switch role {
	case RoleOwner, RoleAdmin:
		return 0
	case RoleVIP:
		return time.Duration(cfg.VIPDetectCooldown) * time.Second
	default:
		return time.Duration(cfg.MemberDetectCooldown) * time.Second
	}
}

func (b *Bot) limitCooldown(ctx context.Context, role Role) time.Duration {
	cfg := b.loadSettings(ctx)
	switch role {
	case RoleOwner, RoleAdmin:
		return 0
	case RoleVIP:
		return time.Duration(cfg.VIPLimitCooldown) * time.Second
	default:
		return time.Duration(cfg.MemberLimitCooldown) * time.Second
	}
}
