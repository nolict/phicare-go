#!/usr/bin/env bash
# Start phicare bot. Rebuilds via setup.sh first (skips prompts when .env is filled).
set -euo pipefail
cd "$(dirname "$0")"

./setup.sh
exec ./phicare bot "$@"
