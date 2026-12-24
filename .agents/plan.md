# Implementation & verification plan

## Slice 1 (done)

1. `internal/wa`: payload builder (XEdDSA signed prekey, token), phone parsing, HTTP client,
   response classifier, parallel session-rotating probe engine.
2. `internal/proxy`: ghostproxies session URL builder.
3. `cmd/phicare`: `check` subcommand reading numbers from args or `--file`.
4. Live run against the 14 Ecuador test numbers through ghostproxies.

## Verification

- `go vet ./...` — pass
- `go test ./...` — pass
- `go build ./...` — pass
- Live 2026-12-24 via ghostproxies, `method=wa_old`, `WA_VERSION=2.26.47.73`:
  11/14 authentic (cooldown/ok), 2 `number_blocked`, 1 placeholder `rate_limited`,
  1 transient `error`, total 32s.

## Next

Telegram bot layer (not started).

## Benchmark 2026-12-24 (51 `+972` numbers, ghostproxies sessions)

Same proxy, `method=wa_old`, `WA_VERSION=2.26.47.73`, 6 attempts, 2 numbers in parallel,
timeout 8s, workers/wave 3.

| Tool | Total | Authentic | Avg/number | Median/number |
|---|---|---|---|---|
| phicare-go | 101.7s | 45/51 | 3.95s | 3.48s |
| phicare (Bun) | 150.7s | 33/51 | 5.80s | 5.95s |

32 numbers authentic on both; 31/32 had consistent cooldowns (countdown adjusted). All 13 Go-only
authentic results were phicare errors (6) or `rate_limited` (7). Exit IP randomization means runs
are not perfectly controlled; rerun before drawing hard conclusions after server changes.

## Slice 2: simple Telegram bot (done, pending token smoke)

- `internal/bot`: long-poll `/start` + parse numbers from message text + reply with formatted result.
- `phicare bot` subcommand; optional `ALLOWED_CHAT_IDS` allowlist.
- Verified: `go vet`, `go test`, `go build`; live bot run requires `BOT_TOKEN`.
