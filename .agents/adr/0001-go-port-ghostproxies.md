# ADR 0001: Go port with ghostproxies session rotation

Status: Accepted

## Context

`../phicare` is TypeScript/Bun and uses an Oxylabs proxy pool with session tokens. The user wants a
faster Go implementation, using one provider: ghostproxies at
`gate.ghostproxies.net:8080` with user `res-us`. The Telegram bot should come after live cooldown
checks work.

## Decision

- Port the core WhatsApp registration/cooldown protocol to Go (stdlib HTTP + `edwards25519` and
  `x/crypto/curve25519` for the Signal-style signed prekey).
- Represent the proxy as one URL template; per attempt derive
  `<user>-session-<id>@<host>:<port>` so each attempt has a distinct exit IP.
- Keep the authentic-vs-placeholder classification rules identical to `../phicare`.
- Verify live against the user's 14 `+593` test numbers before building any bot layer.

## Consequences

- No proxy pool management or DB needed for the checker.
- Session ids are short-lived; a fresh session per attempt means retries do not reuse a filtered IP.
- The Telegram bot and Postgres persistence remain a later slice.
