<p align="center">
  <img src=".agents/logo/phicare-icon.svg" width="112" alt="Phicare">
</p>

<h1 align="center">Phicare</h1>

<p align="center">
  Fast WhatsApp OTP cooldown checker — Go CLI and Telegram bot.<br>
  Session-rotated ghostproxies, XEdDSA signed registration payloads, and response classification
  ported from <a href="../phicare">phicare</a>.
</p>

<p align="center">
  <a href="#quick-start"><strong>Quick Start</strong></a> ·
  <a href="#telegram-bot">Telegram Bot</a> ·
  <a href="#cli">CLI</a> ·
  <a href="#architecture">Architecture</a>
</p>

## Quick Start

```bash
cp .env.example .env
./setup.sh            # installs Go if missing, fills .env, builds ./phicare
./start.sh            # rebuilds and starts the Telegram bot
```

`setup.sh` prompts only for missing `DATABASE_URL`, `BOT_TOKEN`, and `OWNER_ID`, then builds the
binary. Safe to re-run.

```bash
./phicare check --proxy http://user:pass@gate.ghostproxies.net:8080 --method wa_old +593961004191
./phicare check --proxy ... --file numbers.txt --attempts 8 --workers 3
./phicare check --proxy ... --json +593961004191
```

Each attempt uses a fresh ghostproxies session (`<user>-session-<id>@gate...`), so every probe
exits a different residential IP. The checker stops at the first authentic answer; filtered-IP
placeholders (`rate_limited`) are retried on new sessions.

| Menu | What it does |
| --- | --- |
| **Detect Cooldown** | Send one or more numbers. Status streams live, then a summary is grouped into Ready OTP, Cooldown, Blocked, Unregistered, and Failed. Failed numbers come with a copy-ready block to re-check later. |
| **Limit Check** | Pick SMS, Voice, Flash Call, or Device, then send one number. Repeats OTP requests to measure the limit. |
| **Account** | Role, active period, batch quota, cooldown, and daily/lifetime usage. |
| **Panel Admin** | Users & VIP, Access Control (required channels, log channel), Proxies, Settings (batch limits, cooldowns), and Administrators (owner only). |

Every Detect Cooldown and Limit Check result is also posted to the configured log channel with
user, role, status, counts, and WIB timestamp.

### Roles

| Role | Batch limit | Cooldown (detect) | Notes |
| --- | --- | --- | --- |
| `owner` | 100 | none | Set via `OWNER_ID`; manages admins. |
| `admin` | 100 | none | Granted from Panel Admin; bypasses the join gate. |
| `vip` | 50 | 3 s | Active until `vip_expires_at`. |
| `member` | 5 | 5 s | Default. |

Batch limits and cooldowns are editable from Panel Admin; values above are the defaults.

### Gate

Admins add channels under **Panel Admin > Access Control > Required Channels**. Non-admin users
must join all listed channels and press **Verify** before using the bot. The bot has to be a member
or administrator of each channel.

### Proxies

The bot starts without proxies; checks fail until at least one is added under
**Panel Admin > Proxies**. Add one URL per message.

- Gateway URL (`http://user:pass@gate.ghostproxies.net:8080`) gets a fresh `-session-<id>` per
  attempt, so every probe exits a different residential IP.
- Flat `host:port:user:pass` entries are treated as static-IP proxies and used as-is.
- A failing proxy is put to sleep for a cooldown window; the bot fails over to the next healthy proxy.
- Re-adding a URL resets its failed status.

No proxy setting lives in `.env`; CLI `check` takes its proxy from flags.

### Commands

| Command | Description |
| --- | --- |
| `/start`, `/menu` | Main menu with role and quota summary. |
| `/detect` | Start Detect Cooldown. |
| `/limit` | Start Limit Check. |
| `/account` | Account and usage. |
| `/admin` | Admin panel (admins). |
| `/help` | Usage guide. |
| `/cancel`, `/batal` | Abort current input. |

### Bot flags

`--token` (or `BOT_TOKEN`), `--database` (or `DATABASE_URL`), `--owner-id` (or `OWNER_ID`),
`--allowed-chats` (or `ALLOWED_CHAT_IDS`, empty = everyone), `--method` (default `wa_old`),
`--attempts` (8), `--workers` (3), `--timeout` (8s).

## CLI

```bash
./phicare check --proxy http://user:pass@gate.ghostproxies.net:8080 +593961004191
./phicare check --proxy 'host:port:user:pass' +593961004191
./phicare check --proxy-file proxies.txt --file numbers.txt --attempts 8 --workers 3
./phicare check --proxy ... --json +593961004191
```

`--proxy-file` lists one proxy per line (mixed gateway and static entries are fine).

| Flag | Default | Description |
| --- | --- | --- |
| `--method` | `wa_old` | `sms`, `voice`, `flash`, or `wa_old`. |
| `--attempts` | 8 | Max proxy sessions per number. |
| `--workers` | 3 | Parallel sessions per number. |
| `--timeout` | 8s | Per-attempt timeout. |
| `--parallel` | 24 | Numbers checked concurrently. |
| `--session-prefix` | random | Session id prefix. |
| `--json` | off | Emit JSON. |
| `--verbose` | off | Per-attempt details on stderr. |

The checker stops at the first authentic answer; filtered-IP placeholders (`rate_limited`) are
retried on new sessions and never reported as real cooldowns.

## Configuration

| Variable | Required | Description |
| --- | --- | --- |
| `BOT_TOKEN` | bot | Telegram bot token from [@BotFather](https://t.me/BotFather). |
| `DATABASE_URL` | bot | PostgreSQL URL (users, roles, gate, proxies, settings). |
| `OWNER_ID` | bot | Owner Telegram numeric id (comma-separated allowed). |
| `ALLOWED_CHAT_IDS` | no | Comma-separated allowed chat ids; empty means everyone. |
| `WA_VERSION` | no | Client version for UA and token hash. Default `2.26.47.73` (live-verified). |
| `WA_ENDPOINT` | no | Override endpoint. |
| `WA_TOKEN_SALT` | no | Override token salt. |
| `WA_DEBUG` | no | Non-empty enables debug logging. |

`WA_VERSION` must stay at `2.26.47.73` unless WhatsApp changes it: `2.26.33.73` returns
`old_version` and `2.26.49+` returns `temporarily_unavailable`.

## Architecture

```mermaid
flowchart LR
  numbers --> ParsePhone --> payload[buildRegistrationPayload<br/>XEdDSA prekey] --> requestCode[requestCode<br/>GET /v2/code] --> normalizeResponse
  proxy[Proxy session n] --> requestCode
  normalizeResponse -- authentic --> report
  normalizeResponse -- rate_limited --> proxy
```

- `cmd/phicare` — CLI (`check`, `bot`).
- `internal/wa` — payload signing, HTTP, response classification, probe engine.
- `internal/bot` — Telegram long-poll handler, menus, gate, admin panel, reply formatting.
- `internal/db` — PostgreSQL store (users, roles, usage, proxies, settings).
- `internal/proxy` — ghostproxies session URL builder.

A response is authentic only when it contains `fallback_methods` or `num_visible_dbs_methods`;
placeholders without them (and with `reason=no_routes` or three equal wait fields) are
`rate_limited` and retried. The classification matches
`../phicare/core/services/check.ts`; the signed prekey algorithm is Signal-style XEdDSA, not stock
Ed25519.

### Docs

- [Architecture](.agents/architecture.md)
- [ADR 0001](.agents/adr/0001-go-port-ghostproxies.md)
- [Implementation plan](.agents/plan.md)
- [Gotchas](.agents/gotchas.md)

## Development

```bash
go build ./...
go test ./...
go vet ./...
```

Go 1.27+.

