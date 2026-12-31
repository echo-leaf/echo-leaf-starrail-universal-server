#!/data/data/com.termux/files/usr/bin/bash
set -euo pipefail

SUS_HOME="${SUS_HOME:-$HOME/sus}"
SUS_BIN="${SUS_BIN:-$SUS_HOME/sus-server}"
PID_FILE="$SUS_HOME/sus.pid"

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

cmd="$(ps -p "$pid" -o args= 2>/dev/null || true)"
if [[ "$cmd" != *"$SUS_BIN"* ]]; then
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
