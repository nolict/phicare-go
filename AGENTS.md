# AGENTS.md

## Overview

`phicare-go` is a Go port of `../phicare`: WhatsApp OTP cooldown checking through ghostproxies
residential sessions, with a simple Telegram bot (`/start`, then send number(s)).

## Commands

```bash
go build ./...
go test ./...
go vet ./...
go run ./cmd/phicare check --file numbers.txt
go run ./cmd/phicare bot
```

## Source map

- `cmd/phicare` — CLI (`check` and `bot` subcommands).
- `internal/wa` — payload/keys (`keys.go`, `payload.go`), HTTP (`request.go`), response
  classification (`check.go`), retry engine (`engine.go`).
- `internal/bot` — simple Telegram long-poll bot (`/start` + number messages).
- `internal/proxy` — ghostproxies session URL builder.
- `.agents/` — architecture, ADR, plan, gotchas.

## MUST

- Keep the authentic-vs-placeholder classification identical to `../phicare/core/services/check.ts`.
- Keep the Signal-style signed prekey algorithm (`keys.go`); do not swap in stock Ed25519.
- Use a fresh proxy session id per attempt; never reuse a filtered session.
- Send an iOS User-Agent; Android UAs are rejected by the endpoint.
- Use `WA_VERSION=2.26.47.73` unless the server changes; verify live before bumping.

## NEVER

- Commit `.env`, `BOT_TOKEN`, or proxy credentials.
- Report placeholder responses as real cooldowns.

## Commit convention

Conventional Commits, one line, no body: `type(scope): message`.

## Documentation

- Architecture: `.agents/architecture.md`
- ADRs: `.agents/adr/`
- Gotchas: `.agents/gotchas.md`
- Plan: `.agents/plan.md`
