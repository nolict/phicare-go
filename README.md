# phicare-go

Go port of `../phicare` focused on a fast, accurate WhatsApp OTP cooldown checker.
No Telegram bot yet.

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

Send `/start`, then send one or more phone numbers. The bot checks each number and replies with
status, authentic/placeholder marker, per-method waits, attempts, and elapsed time. Set
`ALLOWED_CHAT_IDS` (comma-separated) to restrict access.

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
