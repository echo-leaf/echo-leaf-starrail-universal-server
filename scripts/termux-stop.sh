#!/data/data/com.termux/files/usr/bin/bash
set -euo pipefail
umask 077

SUS_HOME="${SUS_HOME:-$HOME/sus}"
SUS_BIN="${SUS_BIN:-$SUS_HOME/sus-server}"
PID_FILE="$SUS_HOME/sus.pid"
LOCK_DIR="$SUS_HOME/.lifecycle.lock"

if [[ -d "$SUS_HOME/.update.lock" && "${SUS_UPDATE_IN_PROGRESS:-0}" != "1" ]]; then
  echo "A SUS binary update is in progress; refusing concurrent lifecycle operation." >&2
  exit 1
fi

if [[ ! -d "$SUS_HOME" ]]; then
  echo "No SUS home directory found; SUS is not running."
  exit 0
fi

if [[ "${SUS_UPDATE_IN_PROGRESS:-0}" == "1" ]]; then
  [[ -d "$LOCK_DIR" ]] || { echo "Updater lifecycle lock is missing; refusing to proceed." >&2; exit 1; }
else
  if ! mkdir "$LOCK_DIR" 2>/dev/null; then
    echo "Another SUS start/stop operation is already in progress." >&2
    exit 1
  fi
  trap 'rmdir "$LOCK_DIR" 2>/dev/null || true' EXIT
fi

process_argv0() {
  local argv0=""
  [[ -r "/proc/$1/cmdline" ]] || return 1
  IFS= read -r -d "" argv0 < "/proc/$1/cmdline" || [[ -n "$argv0" ]]
  [[ -n "$argv0" ]] || return 1
  printf "%s" "$argv0"
}

if [[ ! -f "$PID_FILE" ]]; then
  echo "No SUS PID file found."
  exit 0
fi

pid="$(cat "$PID_FILE" 2>/dev/null || true)"
if [[ ! "$pid" =~ ^[0-9]+$ ]]; then
  echo "Invalid PID file; refusing to signal an unknown process." >&2
  exit 1
fi

if ! kill -0 "$pid" 2>/dev/null; then
  rm -f "$PID_FILE"
  echo "SUS is not running."
  if command -v termux-wake-unlock >/dev/null 2>&1; then termux-wake-unlock || true; fi
  exit 0
fi

argv0="$(process_argv0 "$pid" 2>/dev/null || true)"
if [[ -z "$argv0" || "$argv0" != "$SUS_BIN" ]]; then
  echo "PID $pid does not match the configured SUS binary; refusing to signal it." >&2
  exit 1
fi

kill -TERM "$pid"
for _ in {1..20}; do
  if ! kill -0 "$pid" 2>/dev/null; then
    rm -f "$PID_FILE"
    if command -v termux-wake-unlock >/dev/null 2>&1; then termux-wake-unlock || true; fi
    echo "SUS stopped cleanly."
    exit 0
  fi
  sleep 0.5
done

echo "SUS has not exited after 10 seconds. No SIGKILL was sent; inspect logs before retrying." >&2
exit 1
