#!/data/data/com.termux/files/usr/bin/bash
set -uo pipefail

SUS_HOME="${SUS_HOME:-$HOME/sus}"
SUS_BIN="${SUS_BIN:-$SUS_HOME/sus-server}"
SUS_DATA_DIR="${SUS_DATA_DIR:-$SUS_HOME/data}"
SUS_ENGINE_ROOT="${SUS_ENGINE_ROOT:-$SUS_HOME/engines}"
SUS_ADDR="${SUS_ADDR:-127.0.0.1:8787}"
BASE_URL="http://$SUS_ADDR"
PID_FILE="$SUS_HOME/sus.pid"
TOKEN_FILE="$SUS_HOME/control-token"
FAILED=0

ok()   { printf '[ OK ] %s\n' "$*"; }
warn() { printf '[WARN] %s\n' "$*"; }
fail() { printf '[FAIL] %s\n' "$*"; FAILED=1; }

process_argv0() {
  local argv0=""
  [[ -r "/proc/$1/cmdline" ]] || return 1
  IFS= read -r -d "" argv0 < "/proc/$1/cmdline" || [[ -n "$argv0" ]]
  [[ -n "$argv0" ]] || return 1
  printf '%s' "$argv0"
}

echo "=== SUS Termux status ==="
echo "SUS_HOME: $SUS_HOME"
echo "SUS_BIN:  $SUS_BIN"
echo "SUS_ADDR: $SUS_ADDR"

if [[ -f "$PID_FILE" ]]; then
  pid="$(cat "$PID_FILE" 2>/dev/null || true)"
  if [[ "$pid" =~ ^[0-9]+$ ]] && kill -0 "$pid" 2>/dev/null; then
    argv0="$(process_argv0 "$pid" 2>/dev/null || true)"
    if [[ "$argv0" == "$SUS_BIN" ]]; then
      ok "SUS process is alive and PID identity matches ($pid)"
    else
      fail "PID $pid is alive but does not match SUS_BIN; no signal was sent"
      printf '      observed argv0: %s\n' "${argv0:-<unavailable>}"
    fi
  else
    warn "PID file exists but its process is not running"
  fi
else
  warn "No SUS PID file found"
fi

if command -v curl >/dev/null 2>&1; then
  if curl --silent --show-error --fail --max-time 3 "$BASE_URL/health"; then
    echo
    ok "health endpoint responded"
  else
    echo
    fail "health endpoint did not respond"
  fi

  if curl --silent --show-error --fail --max-time 5 "$BASE_URL/api/runtime"; then
    echo
    ok "runtime diagnostics endpoint responded"
  else
    echo
    warn "runtime diagnostics endpoint unavailable"
  fi
else
  fail "curl is not installed (run: pkg install curl)"
fi

if [[ -d "$SUS_DATA_DIR" ]]; then
  if command -v df >/dev/null 2>&1; then
    echo "=== Data filesystem ==="
    df -h "$SUS_DATA_DIR" 2>/dev/null || warn "could not read filesystem capacity"
  fi
else
  warn "Data directory does not exist yet: $SUS_DATA_DIR"
fi

if [[ -d "$SUS_ENGINE_ROOT" ]]; then
  ok "engine root exists: $SUS_ENGINE_ROOT"
else
  warn "engine root does not exist: $SUS_ENGINE_ROOT"
fi

TOKEN="${SUS_CONTROL_TOKEN:-}"
if [[ -z "$TOKEN" && -s "$TOKEN_FILE" ]]; then
  TOKEN="$(cat "$TOKEN_FILE" 2>/dev/null || true)"
fi
if [[ -n "$TOKEN" && ${#TOKEN} -ge 32 ]] && command -v curl >/dev/null 2>&1; then
  echo "=== Authenticated instance inventory ==="
  if curl --silent --show-error --fail --max-time 5 \
    -H "Authorization: Bearer $TOKEN" "$BASE_URL/api/instances"; then
    echo
    ok "instance inventory endpoint responded"
  else
    echo
    warn "could not read instance inventory (check token and server configuration)"
  fi
  unset TOKEN
elif [[ -s "$TOKEN_FILE" ]]; then
  warn "control token file exists but is empty or shorter than 32 characters"
else
  warn "control token not available; authenticated inventory check skipped"
fi

if [[ "$FAILED" -ne 0 ]]; then
  echo "SUS status check found a critical problem."
  exit 1
fi

echo "SUS status check finished. Warnings above require operator review."
