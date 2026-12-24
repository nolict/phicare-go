# Gotchas

- WhatsApp endpoint `v.whatsapp.net/v2/code` rejects old client versions. Live on 2026-12-24:
  `2.26.33.73` -> `old_version`, `2.26.49+` -> `temporarily_unavailable`, `2.26.47.73` works.
  The version feeds both the User-Agent and the token hash (`md5(salt + md5(version) + number)`).
- ghostproxies sticky sessions: append `-session-<id>` to the username
  (`res-us-session-abc123`). Verified different exit IPs per id.
- Filtered IPs return uniform waits (e.g. all `3600`) with `reason=no_routes`/`too_recent` and no
  `fallback_methods`. Treat as `rate_limited` and retry on a new session.
- An authentic answer includes `fallback_methods` or `num_visible_dbs_methods`.
- `number_blocked` (reason `blocked` with `violation_type`/`in_app_ban_appeal`) is terminal and
  trustworthy, not a proxy failure.
- Live run 2026-12-24 on 14 `+593` numbers: 11 authentic (cooldown/ok), 2 `number_blocked`,
  1 placeholder `rate_limited`, 1 transient `error`.
- Benchmark 51 `+972` numbers: Go got more authentic answers than phicare (45 vs 33 at equal 8s
  timeout). When both were authentic, values matched 31/32. Difference is coverage (phicare errors
  and placeholders), not protocol accuracy. Runs were sequential, not interleaved, so the exact
  cause (engine/HTTP stack vs server timing) is not proven yet.
