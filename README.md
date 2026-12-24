# phicare-go
Go port of `../phicare` focused on a fast, accurate WhatsApp OTP cooldown checker,
with a compact Telegram bot.

## Requirements

- Go 1.27+
- ghostproxies gateway URL with credentials (added via Panel Admin for the bot, `--proxy` for CLI)

## Setup

```bash
cp .env.example .env
export $(grep -v '^#' .env | xargs)
go build -o phicare ./cmd/phicare
```

## Usage

```bash
./phicare check --proxy http://user:pass@gate.ghostproxies.net:8080 --method wa_old +593961004191
./phicare check --proxy ... --file numbers.txt --attempts 8 --workers 3
./phicare check --proxy ... --json +593961004191
```

Each attempt uses a fresh ghostproxies session (`<user>-session-<id>@gate...`), so every probe
exits a different residential IP. The checker stops at the first authentic answer; filtered-IP
placeholders (`rate_limited`) are retried on new sessions.

### Telegram bot
```bash
# put BOT_TOKEN=... (from @BotFather) in .env
./phicare bot
```
Bot membutuhkan PostgreSQL (Aiven) lewat `DATABASE_URL`. Schema dibuat otomatis saat start.

Menus:
- **Detect Cooldown** — send one or more numbers (comma, newline, or labeled `Nomor: ...`
  lines). Results are grouped into Ready OTP, Cooldown, Blocked, Tidak Terdaftar, and Gagal.
  Placeholder responses are reported as failed, never as real cooldowns.
- **Limit Nomor** — pick SMS, Voice, Flash Call, or Device, then send one number.
- **Akun** — peran, masa aktif VIP, quota, dan pemakaian.
- **Panel Admin** (admin/owner) — daftar user, kelola VIP, kelola admin (owner),
  proxies, wajib join channel, dan log channel.

Proxy bot dikelola sepenuhnya dari **Panel Admin > Proxies** (tambah/hapus, satu URL per baris).
Tidak ada setting proxy di `.env`. Bot start tanpa proxy; check akan gagal sampai proxy aktif
ditambahkan.

Roles:
- `owner` — dari `OWNER_ID` di `.env`; bisa kelola admin.
- `admin` — diberikan dari Panel Admin; bypass gate dan quota.
- `vip` — aktif sampai `vip_expires_at`; default batch 50.
- `member` — default batch 5.

Quota, cooldown, channel wajib join, log channel, role, dan proxy diberikan semua lewat
**Panel Admin**. Tidak perlu setting role/quota/proxy di `.env`.

Gate & log:
- **Wajib Join** — admin adds channels; non-admin users must join all listed channels and
  press Verifikasi before using the bot. Bot must be a member/administrator of each channel.
- **Log Channel** — every Detect Cooldown and Limit Nomor result is sent to the configured
  log channel with user, role, status, counts, and WIB timestamp.

Flags: `--database` (or `DATABASE_URL`), `--owner-id` (or `OWNER_ID`), `--method` (detect method, default `wa_old`),
`--attempts`, `--workers`, `--timeout`, `--allowed-chats` (or `ALLOWED_CHAT_IDS`).

CLI `check` still needs `--proxy` because it has no admin panel.

The default `WA_VERSION` is `2.26.47.73` (live-verified). `2.26.33.73` now returns `old_version`;
`2.26.49+` returns `temporarily_unavailable`. Override with `WA_VERSION`.

## Layout

```
cmd/phicare/       CLI (`check`, `bot`)
internal/wa/       payload signing, HTTP, classification, probe engine
internal/bot/      Telegram long-poll handler and reply formatting
internal/proxy/    ghostproxies session URL builder
.agents/           architecture, ADR, plan, gotchas
```

## Docs

- [Architecture](.agents/architecture.md)
- [ADR 0001](.agents/adr/0001-go-port-ghostproxies.md)
- [Implementation plan](.agents/plan.md)
- [Gotchas](.agents/gotchas.md)
