#!/data/data/com.termux/files/usr/bin/bash
set -euo pipefail
umask 077

SUS_HOME="${SUS_HOME:-$HOME/sus}"
SUS_BIN="${SUS_BIN:-$SUS_HOME/sus-server}"
SCRIPT_DIR="${SUS_SCRIPT_DIR:-$SUS_HOME/scripts}"
START_HELPER="${SUS_START_HELPER:-$SCRIPT_DIR/termux-start.sh}"
STOP_HELPER="${SUS_STOP_HELPER:-$SCRIPT_DIR/termux-stop.sh}"
BACKUP_DIR="$SUS_HOME/backups"
UPDATE_LOCK="$SUS_HOME/.update.lock"
LIFECYCLE_LOCK="$SUS_HOME/.lifecycle.lock"

usage() {
  echo "Usage: susctl update <candidate-binary> <expected-sha256>"
  echo "The candidate is copied locally; no network download is performed."
}

fail() { echo "ERROR: $*" >&2; exit 1; }

candidate="${1:-}"
expected_sha="${2:-}"
if [[ -z "$candidate" || -z "$expected_sha" || $# -ne 2 ]]; then
  usage >&2
  exit 2
fi
[[ "$expected_sha" =~ ^[[:xdigit:]]{64}$ ]] || fail "expected SHA-256 must be exactly 64 hexadecimal characters"
[[ -f "$candidate" && ! -L "$candidate" && -x "$candidate" ]] || fail "candidate must be a regular, non-symlink executable file"
[[ -x "$SUS_BIN" && -f "$SUS_BIN" && ! -L "$SUS_BIN" ]] || fail "installed SUS binary is missing, not executable, or is a symlink"
[[ "$candidate" != "$SUS_BIN" ]] || fail "candidate must not be the live SUS binary"

command -v sha256sum >/dev/null 2>&1 || fail "sha256sum is required"
actual_sha="$(sha256sum "$candidate" | awk '{print $1}')"
[[ "${actual_sha,,}" == "${expected_sha,,}" ]] || fail "candidate SHA-256 mismatch; running service was not touched"
[[ -f "$START_HELPER" && -f "$STOP_HELPER" ]] || fail "Termux start/stop helpers are missing"
mkdir -p "$BACKUP_DIR"
chmod 700 "$SUS_HOME" "$BACKUP_DIR"

# Serialize updates and exclude concurrent start/stop/restart operations.
if ! mkdir "$UPDATE_LOCK" 2>/dev/null; then
  fail "another update is already in progress"
fi
HAVE_UPDATE_LOCK=1
HAVE_LIFECYCLE_LOCK=0
cleanup() {
  if (( HAVE_LIFECYCLE_LOCK )); then
    rmdir "$LIFECYCLE_LOCK" 2>/dev/null || true
  fi
  if (( HAVE_UPDATE_LOCK )); then
    rmdir "$UPDATE_LOCK" 2>/dev/null || true
  fi
}
trap cleanup EXIT
if ! mkdir "$LIFECYCLE_LOCK" 2>/dev/null; then
  fail "a start/stop operation is already in progress; retry after it finishes"
fi
HAVE_LIFECYCLE_LOCK=1

stamp="$(date +%Y%m%d-%H%M%S)"
backup="$BACKUP_DIR/sus-server.$stamp"
[[ ! -e "$backup" ]] || fail "backup path already exists: $backup"
tmp="$SUS_HOME/.sus-server.update.$$"
rollback_tmp="$SUS_HOME/.sus-server.rollback.$$"
cleanup_files() { rm -f "$tmp" "$rollback_tmp"; }
trap 'cleanup_files; cleanup' EXIT

cp -p "$SUS_BIN" "$backup"
chmod 700 "$backup"
backup_sha="$(sha256sum "$backup" | awk '{print $1}')"
old_sha="$(sha256sum "$SUS_BIN" | awk '{print $1}')"
[[ "$backup_sha" == "$old_sha" ]] || fail "backup verification failed; running service was not stopped"

cp "$candidate" "$tmp"
chmod 700 "$tmp"
staged_sha="$(sha256sum "$tmp" | awk '{print $1}')"
[[ "${staged_sha,,}" == "${expected_sha,,}" ]] || fail "staged candidate verification failed; running service was not stopped"

echo "Verified candidate SHA-256: $actual_sha"
echo "Verified rollback copy: $backup"

if ! SUS_UPDATE_IN_PROGRESS=1 bash "$STOP_HELPER"; then
  fail "graceful stop failed; installed binary was not replaced. Inspect SUS logs."
fi

if ! mv -f "$tmp" "$SUS_BIN"; then
  echo "Replacement failed; attempting to restore the original binary." >&2
  cp "$backup" "$rollback_tmp"
  chmod 700 "$rollback_tmp"
  mv -f "$rollback_tmp" "$SUS_BIN"
  SUS_UPDATE_IN_PROGRESS=1 bash "$START_HELPER" || echo "WARNING: old binary restored but restart failed; backup: $backup" >&2
  fail "atomic replacement failed; rollback attempted"
fi

if SUS_UPDATE_IN_PROGRESS=1 bash "$START_HELPER"; then
  echo "SUS update completed and health check passed."
  echo "Previous binary backup: $backup"
  # Keep the three newest timestamped backups; only files with our exact prefix are eligible.
  mapfile -t backups < <(ls -1t "$BACKUP_DIR"/sus-server.* 2>/dev/null || true)
  if (( ${#backups[@]} > 3 )); then
    for old in "${backups[@]:3}"; do rm -f -- "$old"; done
  fi
  exit 0
fi

echo "New binary failed its startup/health check; rolling back." >&2
if SUS_UPDATE_IN_PROGRESS=1 bash "$STOP_HELPER"; then
  cp "$backup" "$rollback_tmp"
  chmod 700 "$rollback_tmp"
  mv -f "$rollback_tmp" "$SUS_BIN"
  if SUS_UPDATE_IN_PROGRESS=1 bash "$START_HELPER"; then
    echo "Rollback succeeded; previous SUS binary is healthy." >&2
  else
    echo "CRITICAL: rollback binary restored but SUS did not become healthy. Backup: $backup" >&2
    exit 3
  fi
else
  echo "CRITICAL: failed to stop the new binary; refusing to overwrite a potentially running executable. Backup: $backup" >&2
  exit 3
fi
exit 1
