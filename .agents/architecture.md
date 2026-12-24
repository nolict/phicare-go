# Architecture

## Scope

`phicare-go` is a Go port of `../phicare`. The first milestone is a standalone WhatsApp OTP cooldown
checker. The Telegram bot is out of scope until the checker is verified live.

## Layout

```
cmd/phicare/         CLI entry point (check subcommand)
internal/wa/         wire protocol + payload signing + response classification + probe engine
internal/proxy/      ghostproxies session-aware proxy URL builder
tests/               Go unit tests (classification, proxy sessions, signing shape)
.agents/             architecture, ADRs, implementation plan
```

## Data flow

```
CLI input numbers ──► internal/wa.ParsePhone
                              │
                              ▼
                    buildRegistrationPayload (XEdDSA signed prekey)
                              │
  proxy session n ──► requestCode (HTTP GET /v2/code?…) ──► normalizeResponse
                              │                                   │
                              ▼                                   ▼
                        retry next session             conclusive? stop and report
```

## Classification invariant

A response is **authentic** only if it contains `fallback_methods` (array) or
`num_visible_dbs_methods`. Responses without them and with `reason=no_routes` or at least 3 equal
wait fields are filtered-IP placeholders (`rate_limited`), not real cooldowns. Copied from
`../phicare` because it was live-validated there.

## Proxy model

`ghostproxies` exposes one gateway with sticky sessions encoded in the username:
`<base-user>-session-<sessionId>:<password>@gate.ghostproxies.net:8080`. Each probe attempt uses a
fresh session id, so every attempt exits a different residential IP. No proxy pool file is needed
for the first milestone.
