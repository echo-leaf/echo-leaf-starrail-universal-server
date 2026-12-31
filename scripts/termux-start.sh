#!/data/data/com.termux/files/usr/bin/bash
set -euo pipefail

SUS_HOME="${SUS_HOME:-$HOME/sus}"
SUS_BIN="${SUS_BIN:-$SUS_HOME/sus-server}"
SUS_DATA_DIR="${SUS_DATA_DIR:-$SUS_HOME/data}"
SUS_ENGINE_ROOT="${SUS_ENGINE_ROOT:-$SUS_HOME/engines}"
SUS_ADDR="${SUS_ADDR:-127.0.0.1:8787}"
LOG_DIR="$SUS_HOME/logs"
LOG_FILE="$LOG_DIR/sus.log"
PID_FILE="$SUS_HOME/sus.pid"

if [[ ! -x "$SUS_BIN" ]]; then
  echo "SUS binary missing or not executable: $SUS_BIN" >&2
  echo "Build/copy the native Android ARM64 binary there, then chmod +x it." >&2
  exit 1
fi

mkdir -p "$SUS_DATA_DIR" "$SUS_ENGINE_ROOT" "$LOG_DIR"
chmod 700 "$SUS_DATA_DIR" "$LOG_DIR"

if [[ -f "$PID_FILE" ]]; then
  old_pid="$(cat "$PID_FILE" 2>/dev/null || true)"
  if [[ "$old_pid" =~ ^[0-9]+$ ]] && kill -0 "$old_pid" 2>/dev/null; then
    old_cmd="$(ps -p "$old_pid" -o args= 2>/dev/null || true)"
    if [[ "$old_cmd" == *"$SUS_BIN"* ]]; then
      echo "SUS is already running (PID $old_pid)."
      exit 0
    fi
  fi
  rm -f "$PID_FILE"
fi

if command -v termux-wake-lock >/dev/null 2>&1; then
  termux-wake-lock || echo "Warning: could not acquire Termux wake lock." >&2
else
  echo "Optional: install Termux:API and run termux-wake-lock to reduce CPU sleep." >&2
fi

nohup env SUS_ADDR="$SUS_ADDR" SUS_DATA_DIR="$SUS_DATA_DIR" SUS_ENGINE_ROOT="$SUS_ENGINE_ROOT" "$SUS_BIN" >>"$LOG_FILE" 2>&1 </dev/null &
pid=$!
printf '%s\n' "$pid" > "$PID_FILE"
chmod 600 "$PID_FILE"

for _ in {1..20}; do
  if ! kill -0 "$pid" 2>/dev/null; then
    echo "SUS exited during startup. Recent log output:" >&2
    tail -n 60 "$LOG_FILE" >&2 || true
    rm -f "$PID_FILE"
    exit 1
  fi
  if command -v curl >/dev/null 2>&1 && curl --silent --fail "http://127.0.0.1:8787/health" >/dev/null; then
    echo "SUS is ready (PID $pid)."
    echo "Health: http://127.0.0.1:8787/health"
    echo "Log: $LOG_FILE"
    exit 0
  fi
  sleep 0.5
done

echo "SUS process is running (PID $pid), but health check did not confirm readiness." >&2
echo "Inspect: tail -n 80 '$LOG_FILE'" >&2
exit 1
