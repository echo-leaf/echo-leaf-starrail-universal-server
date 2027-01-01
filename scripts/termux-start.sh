#!/data/data/com.termux/files/usr/bin/bash
set -euo pipefail
umask 077

SUS_HOME="${SUS_HOME:-$HOME/sus}"
SUS_BIN="${SUS_BIN:-$SUS_HOME/sus-server}"
SUS_DATA_DIR="${SUS_DATA_DIR:-$SUS_HOME/data}"
SUS_MANIFEST="${SUS_MANIFEST:-$SUS_HOME/manifest.json}"
SUS_ENGINE_ROOT="${SUS_ENGINE_ROOT:-$SUS_HOME/engines}"
SUS_ADDR="${SUS_ADDR:-127.0.0.1:8787}"
LOG_DIR="$SUS_HOME/logs"
LOG_FILE="$LOG_DIR/sus.log"
PID_FILE="$SUS_HOME/sus.pid"
TOKEN_FILE="$SUS_HOME/control-token"
LOCK_DIR="$SUS_HOME/.lifecycle.lock"

if [[ -d "$SUS_HOME/.update.lock" && "${SUS_UPDATE_IN_PROGRESS:-0}" != "1" ]]; then
  echo "A SUS binary update is in progress; refusing concurrent lifecycle operation." >&2
  exit 1
fi

if [[ ! -x "$SUS_BIN" ]]; then
  echo "SUS binary missing or not executable: $SUS_BIN" >&2
  echo "Build/copy the native Android ARM64 binary there, then chmod +x it." >&2
  exit 1
fi
if [[ ! -f "$SUS_MANIFEST" || ! -r "$SUS_MANIFEST" ]]; then
  echo "SUS version manifest is missing or unreadable: $SUS_MANIFEST" >&2
  echo "Copy internal/versioning/manifest.json to $SUS_HOME/manifest.json or set SUS_MANIFEST." >&2
  exit 1
fi

mkdir -p "$SUS_DATA_DIR" "$SUS_ENGINE_ROOT" "$LOG_DIR"
chmod 700 "$SUS_HOME" "$SUS_DATA_DIR" "$SUS_ENGINE_ROOT" "$LOG_DIR"

# mkdir is atomic: prevent two launchers from racing and starting duplicate servers.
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

TOKEN_NOTE="provided through SUS_CONTROL_TOKEN environment"
if [[ -z "${SUS_CONTROL_TOKEN:-}" ]]; then
  if [[ ! -s "$TOKEN_FILE" ]]; then
    umask 077
    od -An -N32 -tx1 /dev/urandom | tr -d ' \n' > "$TOKEN_FILE"
  fi
  SUS_CONTROL_TOKEN="$(cat "$TOKEN_FILE")"
  chmod 600 "$TOKEN_FILE"
  TOKEN_NOTE="saved at $TOKEN_FILE (keep it private)"
fi
if [[ ${#SUS_CONTROL_TOKEN} -lt 32 ]]; then
  echo "SUS_CONTROL_TOKEN must contain at least 32 characters." >&2
  exit 1
fi

if ! command -v curl >/dev/null 2>&1; then
  echo "curl is required for the local health check. Install it with: pkg install curl" >&2
  exit 1
fi

if command -v termux-wake-lock >/dev/null 2>&1; then
  termux-wake-lock || echo "Warning: could not acquire Termux wake lock." >&2
else
  echo "Optional: install Termux:API and run termux-wake-lock to reduce CPU sleep." >&2
fi

if [[ -f "$PID_FILE" ]]; then
  old_pid="$(cat "$PID_FILE" 2>/dev/null || true)"
  if [[ "$old_pid" =~ ^[0-9]+$ ]] && kill -0 "$old_pid" 2>/dev/null; then
    old_argv0="$(process_argv0 "$old_pid" 2>/dev/null || true)"
    if [[ -z "$old_argv0" ]]; then
      echo "Cannot verify the existing PID $old_pid through /proc; refusing to start another server." >&2
      exit 1
    fi
    if [[ "$old_argv0" == "$SUS_BIN" ]]; then
      if curl --silent --fail "http://$SUS_ADDR/health" >/dev/null; then
        echo "SUS is already running and healthy (PID $old_pid)."
        exit 0
      fi
      echo "SUS process exists (PID $old_pid) but its health endpoint is not responding." >&2
      echo "Inspect: tail -n 80 '$LOG_FILE'" >&2
      exit 1
    fi
  fi
  rm -f "$PID_FILE"
fi

# Keep bounded historical logs when SUS is next launched. The active process
# is checked above before rotation, and the lifecycle lock prevents a second
# launcher from racing this operation.
if [[ -f "$LOG_FILE" ]]; then
  log_size="$(wc -c < "$LOG_FILE")"
  if [[ "$log_size" =~ ^[0-9]+$ ]] && (( log_size >= 2097152 )); then
    rm -f "$LOG_FILE.3"
    [[ ! -e "$LOG_FILE.2" ]] || mv -f "$LOG_FILE.2" "$LOG_FILE.3"
    [[ ! -e "$LOG_FILE.1" ]] || mv -f "$LOG_FILE.1" "$LOG_FILE.2"
    mv -f "$LOG_FILE" "$LOG_FILE.1"
    chmod 600 "$LOG_FILE.1"
  fi
fi
nohup env SUS_ADDR="$SUS_ADDR" SUS_DATA_DIR="$SUS_DATA_DIR" SUS_MANIFEST="$SUS_MANIFEST" SUS_ENGINE_ROOT="$SUS_ENGINE_ROOT" SUS_CONTROL_TOKEN="$SUS_CONTROL_TOKEN" "$SUS_BIN" >>"$LOG_FILE" 2>&1 </dev/null &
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
  # nohup/env may briefly remain visible as the child while exec is in
  # progress. Give that wrapper a short window to become the configured binary.
  current_argv0=""
  for _identity_attempt in {1..10}; do
    current_argv0="$(process_argv0 "$pid" 2>/dev/null || true)"
    [[ "$current_argv0" == "$SUS_BIN" ]] && break
    kill -0 "$pid" 2>/dev/null || break
    sleep 0.1
  done
  if [[ "$current_argv0" != "$SUS_BIN" ]]; then
    echo "Cannot verify the launched SUS process identity (observed argv0='$current_argv0', expected '$SUS_BIN'); refusing to report readiness." >&2
    tail -n 60 "$LOG_FILE" >&2 || true
    rm -f "$PID_FILE"
    exit 1
  fi
  if curl --silent --fail "http://$SUS_ADDR/health" >/dev/null; then
    # The health endpoint could belong to a different process already bound to
    # the address. Re-check our exact child PID after curl before reporting ready.
    current_argv0="$(process_argv0 "$pid" 2>/dev/null || true)"
    if kill -0 "$pid" 2>/dev/null && [[ "$current_argv0" == "$SUS_BIN" ]]; then
      echo "SUS is ready (PID $pid)."
      echo "Health: http://$SUS_ADDR/health"
      echo "Log: $LOG_FILE"
      echo "Control token: $TOKEN_NOTE."
      exit 0
    fi
    echo "A health endpoint responded, but the launched SUS process exited or changed identity." >&2
    tail -n 60 "$LOG_FILE" >&2 || true
    rm -f "$PID_FILE"
    exit 1
  fi
  sleep 0.5
done

echo "SUS process is running (PID $pid), but health check did not confirm readiness." >&2
echo "Inspect: tail -n 80 '$LOG_FILE'" >&2
exit 1
