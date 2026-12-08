#!/usr/bin/env bash
set +x
set -euo pipefail
RELAY_UPDATER_TOKEN_FILE=${HERDR_GITHUB_TOKEN_FILE:-}
export -n RELAY_UPDATER_TOKEN_FILE
unset GH_TOKEN GITHUB_TOKEN HERDR_GITHUB_TOKEN_FILE

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"

# shellcheck source=common.sh
. "$SCRIPT_DIR/common.sh"

ENV_FILE="$(relay_env_file "$SCRIPT_DIR")"

load_relay_env "$ENV_FILE"
RELAY_UPDATER_TOKEN_FILE=${HERDR_GITHUB_TOKEN_FILE:-$RELAY_UPDATER_TOKEN_FILE}
unset GH_TOKEN GITHUB_TOKEN HERDR_GITHUB_TOKEN_FILE

PATH="/opt/homebrew/bin:/usr/local/bin:/home/linuxbrew/.linuxbrew/bin:$HOME/.local/bin:/usr/bin:/bin:/usr/sbin:/sbin:$PATH"
# Agents often install their CLI into a per-tool bin directory that the service
# PATH does not include (e.g. ~/.opencode/bin). Append any that exist so the
# relay can detect them; base entries keep precedence.
for agent_bin in "$HOME"/.[!.]*/bin; do
    [ -d "$agent_bin" ] && PATH="$PATH:$agent_bin"
done
export PATH
export HERDR_RELAY_HOST="${HERDR_RELAY_HOST:-127.0.0.1}"
export HERDR_RELAY_PORT="${HERDR_RELAY_PORT:-$RELAY_DEFAULT_PORT}"

CLOUDFLARED_BIN="${CLOUDFLARED_BIN:-$(command -v cloudflared || true)}"
CLOUDFLARED_CONFIG="${CLOUDFLARED_CONFIG:-$RELAY_CLOUDFLARED_CONFIG}"

RELAY_BIN="$(relay_binary)"

# A quick tunnel serves the phone from a hostname that changes on every
# launch, so the pairing link has to be built again each time.
QUICK_TUNNEL=0
if [ "${HERDR_CLOUDFLARED_QUICK:-}" = "1" ]; then
    QUICK_TUNNEL=1
fi

if [ -z "${HERDR_TAILSCALE_PORT:-}" ] && [ "$QUICK_TUNNEL" -eq 0 ] && [ -z "$CLOUDFLARED_BIN" ]; then
    echo "cloudflared not found in PATH"
    exit 78
fi

if [ -z "${HERDR_TAILSCALE_PORT:-}" ] && [ "$QUICK_TUNNEL" -eq 0 ] && [ ! -r "$CLOUDFLARED_CONFIG" ]; then
    echo "Cloudflare tunnel config not readable: $CLOUDFLARED_CONFIG"
    exit 78
fi

if [ -z "${HERDR_BIN:-}" ] && command -v herdr >/dev/null 2>&1; then
    HERDR_BIN="$(command -v herdr)"
    export HERDR_BIN
fi

RELAY_PID=""
TUNNEL_PID=""
RUNTIME_DIR="$(dirname "$ENV_FILE")"
TUNNEL_URL_FILE="$RUNTIME_DIR/tunnel-url"

cleanup() {
    if [ -n "$TUNNEL_PID" ] && kill -0 "$TUNNEL_PID" 2>/dev/null; then
        kill "$TUNNEL_PID" 2>/dev/null || true
        wait_for_exit "$TUNNEL_PID" 5
    fi
    if [ -n "$RELAY_PID" ] && kill -0 "$RELAY_PID" 2>/dev/null; then
        kill "$RELAY_PID" 2>/dev/null || true
        wait_for_exit "$RELAY_PID" 5
    fi
    rm -f "$TUNNEL_URL_FILE"
}
trap cleanup EXIT INT TERM

echo "Starting herdr relay on $HERDR_RELAY_HOST:$HERDR_RELAY_PORT"
HERDR_GITHUB_TOKEN_FILE="$RELAY_UPDATER_TOKEN_FILE" "$RELAY_BIN" serve &
RELAY_PID=$!

# A quick tunnel has no configuration file: it gets a fresh hostname on every
# launch. The hostname is published so the console can build a pairing link.
# cloudflared talks to the Cloudflare API over HTTPS, and a corporate HTTP
# proxy in the environment answers that request with something the client
# cannot parse ("failed to parse quick Tunnel ID"). The tunnel data path is
# QUIC, which never used the proxy anyway, so the tunnel runs without it.
QUICK_LOG="$RUNTIME_DIR/cloudflared-quick.log"
QUICK_FAILURES=0

start_quick_tunnel() {
    local wait_seconds=$1
    local waited=0
    rm -f "$TUNNEL_URL_FILE"
    echo "Starting quick cloudflared tunnel for $HERDR_RELAY_HOST:$HERDR_RELAY_PORT"
    (
        unset HERDR_GITHUB_TOKEN_FILE
        unset http_proxy https_proxy all_proxy HTTP_PROXY HTTPS_PROXY ALL_PROXY
        exec "$CLOUDFLARED_BIN" tunnel --config /dev/null --url "http://$HERDR_RELAY_HOST:$HERDR_RELAY_PORT"
    ) >>"$QUICK_LOG" 2>&1 &
    TUNNEL_PID=$!
    while [ "$waited" -lt "$wait_seconds" ]; do
        if ! kill -0 "$TUNNEL_PID" 2>/dev/null; then
            break
        fi
        if [ -n "$RELAY_PID" ] && ! kill -0 "$RELAY_PID" 2>/dev/null; then
            # The relay owns the service lifetime; do not keep waiting for a
            # tunnel that would have nothing to serve.
            break
        fi
        QUICK_URL="$(sed -nE 's/.*(https:\/\/[^ ]*\.trycloudflare\.com).*/\1/p' "$QUICK_LOG" | tail -1)"
        if [ -n "$QUICK_URL" ]; then
            printf '%s\n' "$QUICK_URL" >"$TUNNEL_URL_FILE.tmp"
            mv "$TUNNEL_URL_FILE.tmp" "$TUNNEL_URL_FILE"
            echo "Quick tunnel ready: $QUICK_URL"
            QUICK_FAILURES=0
            return 0
        fi
        sleep 1
        waited=$((waited + 1))
    done
    QUICK_FAILURES=$((QUICK_FAILURES + 1))
    echo "Quick tunnel did not come up (attempt $QUICK_FAILURES); the relay keeps serving locally"
    return 1
}

if [ "$QUICK_TUNNEL" -eq 1 ]; then
    start_quick_tunnel 30 || true
elif [ -z "${HERDR_TAILSCALE_PORT:-}" ]; then
    echo "Starting cloudflared with $CLOUDFLARED_CONFIG"
    (unset HERDR_GITHUB_TOKEN_FILE; exec "$CLOUDFLARED_BIN" tunnel --config "$CLOUDFLARED_CONFIG" run) &
    TUNNEL_PID=$!
fi

# The relay is the local service the console talks to; the tunnel is only
# how a phone reaches it. When the tunnel dies the relay keeps serving
# locally, so the console stays reachable and the tunnel is restarted on its
# own. Only the relay's own exit ends the service.
restart_tunnel() {
    if [ "$QUICK_TUNNEL" -eq 1 ]; then
        # Repeated failures mean Cloudflare is refusing new tunnels for a
        # while, so back off instead of hammering the API.
        local backoff=$((QUICK_FAILURES * 15))
        if [ "$backoff" -gt 120 ]; then
            backoff=120
        fi
        if [ "$backoff" -gt 0 ]; then
            echo "Waiting ${backoff}s before retrying the quick tunnel"
            sleep "$backoff"
        fi
        echo "Restarting quick cloudflared tunnel"
        start_quick_tunnel 30 || true
        return 0
    fi
    echo "Restarting cloudflared with $CLOUDFLARED_CONFIG"
    (unset HERDR_GITHUB_TOKEN_FILE; exec "$CLOUDFLARED_BIN" tunnel --config "$CLOUDFLARED_CONFIG" run) &
    TUNNEL_PID=$!
}

while true; do
    if ! kill -0 "$RELAY_PID" 2>/dev/null; then
        wait "$RELAY_PID" || status=$?
        echo "herdr relay exited with status ${status:-0}"
        exit "${status:-1}"
    fi

    if [ -n "$TUNNEL_PID" ] && ! kill -0 "$TUNNEL_PID" 2>/dev/null; then
        wait "$TUNNEL_PID" || status=$?
        echo "cloudflared exited with status ${status:-0}; restarting it"
        restart_tunnel
    fi

    sleep 5
done
