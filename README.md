# phicare-go
Go port of `../phicare` focused on a fast, accurate WhatsApp OTP cooldown checker,
with a compact Telegram bot.

## Requirements

- Go 1.27+
- ghostproxies gateway URL with credentials (`GHOSTPROXY_URL`)

## Setup

```bash
cp .env.example .env   # fill GHOSTPROXY_URL
export $(grep -v '^#' .env | xargs)
go build -o phicare ./cmd/phicare
```

## Usage

```bash
./phicare check --method wa_old +593961004191
./phicare check --file numbers.txt --attempts 8 --workers 3
./phicare check --json +593961004191
```

Each attempt uses a fresh ghostproxies session (`<user>-session-<id>@gate...`), so every probe
exits a different residential IP. The checker stops at the first authentic answer; filtered-IP
placeholders (`rate_limited`) are retried on new sessions.

### Telegram bot
```bash
# put BOT_TOKEN=... (from @BotFather) in .env
./phicare bot
```
Menus:
- **Detect Cooldown** — send one or more numbers (comma, newline, or labeled `Nomor: ...`
  lines). Results are grouped into Ready OTP, Cooldown, Blocked, Tidak Terdaftar, and Gagal.
  Placeholder responses are reported as failed, never as real cooldowns.
- **Limit Nomor** — pick SMS, Voice, Flash Call, or Device, then send one number. The bot
  repeats the request until the cooldown passes the 300s limit threshold or attempts run out.
- **Bantuan** — formats, commands, and notes.

Flags: `--max-batch` (default 50, max 100), `--method` (detect method, default `wa_old`),
`--attempts`, `--workers`, `--timeout`, `--allowed-chats` (or `ALLOWED_CHAT_IDS`).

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
