#!/usr/bin/env bash
# Setup phicare: install Go if missing, write .env, build binary.
# Safe to re-run: already-filled .env values are skipped.
set -euo pipefail
cd "$(dirname "$0")"

ENV_FILE=".env"
GO_INSTALL_DIR="$HOME/.local/go"

log() { printf '==> %s\n' "$*"; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

# --- Go ---
install_go() {
	command -v curl >/dev/null 2>&1 || command -v wget >/dev/null 2>&1 || die "curl or wget required"
	case "$(uname -m)" in
		x86_64 | amd64) arch=amd64 ;;
		aarch64 | arm64) arch=arm64 ;;
		*) die "unsupported arch: $(uname -m)" ;;
	esac

	local ver
	if command -v curl >/dev/null 2>&1; then
		ver="$(curl -fsSL 'https://go.dev/VERSION?m=text' | head -n1)"
	else
		ver="$(wget -qO- 'https://go.dev/VERSION?m=text' | head -n1)"
	fi
	[ -n "$ver" ] || die "failed to resolve latest Go version"

	local tarball="$ver.linux-$arch.tar.gz"
	local url="https://go.dev/dl/$tarball"
	log "Downloading $ver ($arch)..."
	mkdir -p "$(dirname "$GO_INSTALL_DIR")"
	rm -rf "$GO_INSTALL_DIR"

	if command -v curl >/dev/null 2>&1; then
		curl -fsSL "$url" | tar -C "$(dirname "$GO_INSTALL_DIR")" -xz || die "Go download failed: $url"
	else
		wget -qO- "$url" | tar -C "$(dirname "$GO_INSTALL_DIR")" -xz || die "Go download failed: $url"
	fi
	# tarball extracts to ./go; our target is $HOME/.local/go
	[ -x "$GO_INSTALL_DIR/bin/go" ] || die "Go install failed"

	local profile="$HOME/.bashrc"
	if [ -f "$profile" ] && ! grep -q '\.local/go/bin' "$profile"; then
		printf '\nexport PATH="$HOME/.local/go/bin:$PATH"\n' >>"$profile"
	fi
	export PATH="$GO_INSTALL_DIR/bin:$PATH"
}

if ! command -v go >/dev/null 2>&1; then
	log "Go not found, installing..."
	install_go
fi
log "Go: $(go version)"

# --- .env ---
get_env() {
	[ -f "$ENV_FILE" ] || return 0
	sed -n "s/^[[:space:]]*$1[[:space:]]*=//p" "$ENV_FILE" | tail -n1 | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//'
}

set_env() {
	local key="$1" val="$2"
	if [ -f "$ENV_FILE" ] && grep -q "^[[:space:]]*$key=" "$ENV_FILE"; then
		local tmp
		tmp="$(mktemp)"
		KEY="$key" VAL="$val" awk '
			BEGIN { k = ENVIRON["KEY"]; v = ENVIRON["VAL"] }
			$0 ~ "^[[:space:]]*" k "[[:space:]]*=" { print k "=" v; next }
			{ print }
		' "$ENV_FILE" >"$tmp"
		mv "$tmp" "$ENV_FILE"
	else
		printf '%s=%s\n' "$key" "$val" >>"$ENV_FILE"
	fi
}

# keep existing values; prompt only when missing
ask_var() {
	local key="$1" desc="$2" current val
	current="$(get_env "$key")"
	if [ -n "$current" ]; then
		log "$key: already set, skipped"
		return 0
	fi
	[ -t 0 ] || die "$key missing in $ENV_FILE and no terminal for input"
	while true; do
		read -r -p "$desc: " val
		[ -n "$val" ] && break
		echo "  value required"
	done
	set_env "$key" "$val"
}

touch "$ENV_FILE"
log "Configuring $ENV_FILE"
ask_var DATABASE_URL "PostgreSQL URL (e.g. postgres://user:pass@host:port/db?sslmode=require)"
ask_var BOT_TOKEN "Telegram bot token (from @BotFather)"
ask_var OWNER_ID "Owner Telegram numeric id"
ask_var GHOSTPROXY_URL "Proxy gateway URL (ghostproxies)"

# additive defaults, never overwrite
[ -n "$(get_env WA_VERSION)" ] || set_env WA_VERSION "2.26.47.73"
chmod 600 "$ENV_FILE"

# --- Build ---
log "Building phicare..."
go build -o phicare ./cmd/phicare
log "Done. Run: ./start.sh"
