#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

HOME="$TMP/home"
SUS_HOME="$HOME/sus"
mkdir -p "$SUS_HOME"
SUS_BIN="$SUS_HOME/sus-server"
printf '#!/usr/bin/env sh\nexit 0\n' > "$SUS_BIN"
chmod 700 "$SUS_BIN"
printf '{"schema_version":1,"versions":[]}\n' > "$SUS_HOME/manifest.json"

# Startup must fail closed when its required version manifest is missing.
if HOME="$HOME" SUS_HOME="$SUS_HOME" SUS_BIN="$SUS_BIN" SUS_MANIFEST="$TMP/missing-manifest.json" bash "$ROOT/scripts/termux-start.sh" >"$TMP/start-no-manifest.out" 2>&1; then
  fail "start helper accepted a missing version manifest"
fi
grep -q "version manifest is missing or unreadable" "$TMP/start-no-manifest.out" || fail "start helper did not explain missing manifest"

# Both helpers must refuse to race an already-held lifecycle lock.
mkdir "$SUS_HOME/.lifecycle.lock"
if HOME="$HOME" SUS_HOME="$SUS_HOME" SUS_BIN="$SUS_BIN" bash "$ROOT/scripts/termux-start.sh" >"$TMP/start.out" 2>&1; then
  fail "start helper accepted an existing lifecycle lock"
fi
grep -q "already in progress" "$TMP/start.out" || fail "start helper did not explain lock contention"
if HOME="$HOME" SUS_HOME="$SUS_HOME" SUS_BIN="$SUS_BIN" bash "$ROOT/scripts/termux-stop.sh" >"$TMP/stop-lock.out" 2>&1; then
  fail "stop helper accepted an existing lifecycle lock"
fi
grep -q "already in progress" "$TMP/stop-lock.out" || fail "stop helper did not explain lock contention"
rmdir "$SUS_HOME/.lifecycle.lock"

# A PID belonging to this test shell must never be signalled as SUS.
printf '%s\n' "$$" > "$SUS_HOME/sus.pid"
if HOME="$HOME" SUS_HOME="$SUS_HOME" SUS_BIN="$SUS_BIN" bash "$ROOT/scripts/termux-stop.sh" >"$TMP/stop-mismatch.out" 2>&1; then
  fail "stop helper accepted a PID whose executable did not match SUS_BIN"
fi
grep -q "refusing to signal it" "$TMP/stop-mismatch.out" || fail "stop helper did not report PID identity mismatch"
kill -0 "$$" 2>/dev/null || fail "test process was unexpectedly signalled"
rm -f "$SUS_HOME/sus.pid"

# A stale PID file is safe to clear without signalling any process.
printf '99999999\n' > "$SUS_HOME/sus.pid"
HOME="$HOME" SUS_HOME="$SUS_HOME" SUS_BIN="$SUS_BIN" bash "$ROOT/scripts/termux-stop.sh" >"$TMP/stop-stale.out" 2>&1
[[ ! -e "$SUS_HOME/sus.pid" ]] || fail "stop helper did not remove stale PID file"
grep -q "not running" "$TMP/stop-stale.out" || fail "stop helper did not report stale PID"

# A healthy endpoint may belong to another process. Never report ready unless
# the exact child launched by this helper is still alive after the HTTP check.
FAKE_BIN_DIR="$TMP/fake-bin"
mkdir -p "$FAKE_BIN_DIR"
cat > "$TMP/fake-sus.c" <<'EOF'
#include <unistd.h>
int main(void) {
  sleep(1);
  return 0;
}
EOF
command -v cc >/dev/null 2>&1 || fail "C compiler is required for the process-identity regression test"
cc "$TMP/fake-sus.c" -o "$SUS_BIN"
chmod 700 "$SUS_BIN"
cat > "$FAKE_BIN_DIR/curl" <<'EOF'
#!/usr/bin/env sh
sleep 2
exit 0
EOF
chmod 700 "$FAKE_BIN_DIR/curl"
mkdir -p "$SUS_HOME/logs"
head -c 2097152 /dev/zero > "$SUS_HOME/logs/sus.log"
if HOME="$HOME" SUS_HOME="$SUS_HOME" SUS_BIN="$SUS_BIN" PATH="$FAKE_BIN_DIR:$PATH" bash "$ROOT/scripts/termux-start.sh" >"$TMP/start-false-health.out" 2>&1; then
  fail "start helper reported ready after its launched process exited"
fi
grep -q "launched SUS process exited or changed identity" "$TMP/start-false-health.out" || { cat "$TMP/start-false-health.out" >&2; fail "start helper did not reject an unrelated healthy endpoint"; }
[[ ! -e "$SUS_HOME/sus.pid" ]] || fail "start helper retained PID file for an exited child"
[[ -s "$SUS_HOME/logs/sus.log.1" ]] || fail "start helper did not rotate a full historical log"
[[ -e "$SUS_HOME/logs/sus.log" ]] || fail "start helper did not create a fresh active log"


# The read-only status helper reports a healthy service and fails closed when
# the health endpoint is unavailable. It must not require optional jq tooling.
STATUS_CURL_DIR="$TMP/status-curl-bin"
mkdir -p "$STATUS_CURL_DIR" "$SUS_HOME/data" "$SUS_HOME/engines"
cat > "$STATUS_CURL_DIR/curl" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
url="${!#}"
case "$url" in
  */health)
    [[ "${FAKE_CURL_FAIL_HEALTH:-0}" != "1" ]] || exit 22
    printf '{"service":"SUS","status":"ok"}'
    ;;
  */api/runtime)
    printf '{"goos":"android","goarch":"arm64"}'
    ;;
  *)
    exit 22
    ;;
esac
EOF
chmod 700 "$STATUS_CURL_DIR/curl"
HOME="$HOME" SUS_HOME="$SUS_HOME" SUS_BIN="$SUS_BIN" PATH="$STATUS_CURL_DIR:$PATH" bash "$ROOT/scripts/termux-status.sh" >"$TMP/status-ok.out" 2>&1
grep -q "health endpoint responded" "$TMP/status-ok.out" || fail "status helper did not report healthy endpoint"
grep -q "runtime diagnostics endpoint responded" "$TMP/status-ok.out" || fail "status helper did not report runtime diagnostics"
if HOME="$HOME" SUS_HOME="$SUS_HOME" SUS_BIN="$SUS_BIN" PATH="$STATUS_CURL_DIR:$PATH" FAKE_CURL_FAIL_HEALTH=1 bash "$ROOT/scripts/termux-status.sh" >"$TMP/status-fail.out" 2>&1; then
  fail "status helper returned success when health endpoint was unavailable"
fi
grep -q "health endpoint did not respond" "$TMP/status-fail.out" || fail "status helper did not explain failed health check"

# The unified manager exposes a concise help entry and rejects unknown actions.
HOME="$HOME" SUS_HOME="$SUS_HOME" bash "$ROOT/scripts/susctl.sh" help >"$TMP/susctl-help.out" 2>&1
grep -q "susctl restart" "$TMP/susctl-help.out" || fail "susctl help omitted restart command"
if HOME="$HOME" SUS_HOME="$SUS_HOME" bash "$ROOT/scripts/susctl.sh" unknown >"$TMP/susctl-invalid.out" 2>&1; then
  fail "susctl accepted an unknown command"
fi
grep -q "Unknown command" "$TMP/susctl-invalid.out" || fail "susctl did not explain an unknown command"

# The unified manager must dispatch update arguments to the updater helper.
mkdir -p "$SUS_HOME/scripts"
cat > "$SUS_HOME/scripts/termux-update.sh" <<'EOF'
#!/usr/bin/env bash
printf '%s\\n' "$@" > "$UPDATE_ARGS_FILE"
EOF
chmod 700 "$SUS_HOME/scripts/termux-update.sh"
UPDATE_ARGS_FILE="$TMP/susctl-update-args.out" HOME="$HOME" SUS_HOME="$SUS_HOME" bash "$ROOT/scripts/susctl.sh" update "$TMP/candidate" "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
[[ "$(sed -n '1p' "$TMP/susctl-update-args.out")" == "$TMP/candidate" ]] || fail "susctl did not pass the candidate path to updater"
[[ "$(sed -n '2p' "$TMP/susctl-update-args.out")" == "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" ]] || fail "susctl did not pass the expected digest to updater"


# The updater rejects a bad digest before stopping the service or changing its binary.
UPDATE_HOME="$TMP/update-home"
UPDATE_SUS="$UPDATE_HOME/sus"
UPDATE_SCRIPTS="$UPDATE_SUS/scripts"
mkdir -p "$UPDATE_SCRIPTS"
printf '#!/usr/bin/env sh\necho old\n' > "$UPDATE_SUS/sus-server"
printf '#!/usr/bin/env sh\necho new\n' > "$TMP/candidate"
chmod 700 "$UPDATE_SUS/sus-server" "$TMP/candidate"
cat > "$UPDATE_SCRIPTS/termux-stop.sh" <<'EOF'
#!/usr/bin/env bash
echo stop >> "$CALL_LOG"
EOF
cat > "$UPDATE_SCRIPTS/termux-start.sh" <<'EOF'
#!/usr/bin/env bash
echo start >> "$CALL_LOG"
EOF
chmod 700 "$UPDATE_SCRIPTS/"*.sh
CALL_LOG="$TMP/update-calls.log"
old_digest="$(sha256sum "$UPDATE_SUS/sus-server" | awk '{print $1}')"
if HOME="$UPDATE_HOME" SUS_HOME="$UPDATE_SUS" SUS_BIN="$UPDATE_SUS/sus-server" SUS_SCRIPT_DIR="$UPDATE_SCRIPTS" CALL_LOG="$CALL_LOG" bash "$ROOT/scripts/termux-update.sh" "$TMP/candidate" "$(printf '0%.0s' {1..64})" >"$TMP/update-bad.out" 2>&1; then
  fail "updater accepted a candidate with the wrong digest"
fi
[[ "$(sha256sum "$UPDATE_SUS/sus-server" | awk '{print $1}')" == "$old_digest" ]] || fail "bad digest changed the installed binary"
[[ ! -e "$CALL_LOG" ]] || fail "bad digest stopped or started the running service"

# A verified update uses graceful stop/start helpers and preserves a verified backup.
new_digest="$(sha256sum "$TMP/candidate" | awk '{print $1}')"
mkdir "$UPDATE_SUS/.lifecycle.lock"
if HOME="$UPDATE_HOME" SUS_HOME="$UPDATE_SUS" SUS_BIN="$UPDATE_SUS/sus-server" SUS_SCRIPT_DIR="$UPDATE_SCRIPTS" CALL_LOG="$CALL_LOG" bash "$ROOT/scripts/termux-update.sh" "$TMP/candidate" "$new_digest" >"$TMP/update-lock.out" 2>&1; then
  fail "updater ignored an active lifecycle lock"
fi
[[ ! -e "$UPDATE_SUS/.update.lock" ]] || fail "updater left a stale update lock after lifecycle contention"
[[ -d "$UPDATE_SUS/.lifecycle.lock" ]] || fail "updater removed another operation's lifecycle lock"
rmdir "$UPDATE_SUS/.lifecycle.lock"
HOME="$UPDATE_HOME" SUS_HOME="$UPDATE_SUS" SUS_BIN="$UPDATE_SUS/sus-server" SUS_SCRIPT_DIR="$UPDATE_SCRIPTS" CALL_LOG="$CALL_LOG" bash "$ROOT/scripts/termux-update.sh" "$TMP/candidate" "$new_digest" >"$TMP/update-ok.out" 2>&1
grep -Fx stop "$CALL_LOG" >/dev/null || fail "updater did not call graceful stop"
grep -Fx start "$CALL_LOG" >/dev/null || fail "updater did not call start"
grep -q 'new' "$UPDATE_SUS/sus-server" || fail "updater did not install verified candidate"
backup_count="$(find "$UPDATE_SUS/backups" -maxdepth 1 -type f -name 'sus-server.*' | wc -l)"
[[ "$backup_count" -eq 1 ]] || fail "updater did not retain exactly one rollback backup"

# A failed new-version readiness check must restore the old binary before retrying startup.
ROLLBACK_HOME="$TMP/rollback-home"
ROLLBACK_SUS="$ROLLBACK_HOME/sus"
ROLLBACK_SCRIPTS="$ROLLBACK_SUS/scripts"
mkdir -p "$ROLLBACK_SCRIPTS"
printf '#!/usr/bin/env sh\necho old\n' > "$ROLLBACK_SUS/sus-server"
chmod 700 "$ROLLBACK_SUS/sus-server"
cat > "$ROLLBACK_SCRIPTS/termux-stop.sh" <<'EOF'
#!/usr/bin/env bash
exit 0
EOF
cat > "$ROLLBACK_SCRIPTS/termux-start.sh" <<'EOF'
#!/usr/bin/env bash
count_file="$SUS_HOME/start-count"
count=0
[[ ! -f "$count_file" ]] || count="$(cat "$count_file")"
count=$((count + 1))
printf '%s\n' "$count" > "$count_file"
if (( count == 1 )); then
  grep -q 'new' "$SUS_BIN" && exit 1
fi
grep -q 'old' "$SUS_BIN"
EOF
chmod 700 "$ROLLBACK_SCRIPTS/"*.sh
if HOME="$ROLLBACK_HOME" SUS_HOME="$ROLLBACK_SUS" SUS_BIN="$ROLLBACK_SUS/sus-server" SUS_SCRIPT_DIR="$ROLLBACK_SCRIPTS" bash "$ROOT/scripts/termux-update.sh" "$TMP/candidate" "$new_digest" >"$TMP/update-rollback.out" 2>&1; then
  fail "updater reported success after the candidate failed readiness"
fi
grep -q 'old' "$ROLLBACK_SUS/sus-server" || fail "updater failed to restore the old binary"
[[ "$(cat "$ROLLBACK_SUS/start-count")" -eq 2 ]] || fail "updater did not retry startup after rollback"


# The installer refreshes helpers and the manifest without touching the live binary or token.
INSTALL_HOME="$TMP/install-home"
INSTALL_SUS="$INSTALL_HOME/sus"
INSTALL_PREFIX="$TMP/install-prefix"
mkdir -p "$INSTALL_SUS/scripts" "$INSTALL_PREFIX/bin"
printf 'live-binary-must-stay\n' > "$INSTALL_SUS/sus-server"
printf 'private-token-must-stay\n' > "$INSTALL_SUS/control-token"
printf 'old-start-helper\n' > "$INSTALL_SUS/scripts/termux-start.sh"
printf 'old-manager\n' > "$INSTALL_PREFIX/bin/susctl"
HOME="$INSTALL_HOME" SUS_HOME="$INSTALL_SUS" PREFIX="$INSTALL_PREFIX" bash "$ROOT/scripts/install-termux.sh" >"$TMP/install.out" 2>&1
grep -q 'live-binary-must-stay' "$INSTALL_SUS/sus-server" || fail "installer modified the live SUS binary"
grep -q 'private-token-must-stay' "$INSTALL_SUS/control-token" || fail "installer modified the private API token"
grep -q 'SUS version manifest' "$INSTALL_SUS/scripts/termux-start.sh" || fail "installer did not install the current start helper"
cmp "$ROOT/internal/versioning/manifest.json" "$INSTALL_SUS/manifest.json" >/dev/null || fail "installer did not install the repository manifest"
backup_dir="$(find "$INSTALL_SUS/backups" -maxdepth 1 -type d -name 'termux-helpers.*' | head -n 1)"
[[ -n "$backup_dir" ]] || fail "installer did not preserve existing helper backups"
grep -q 'old-start-helper' "$backup_dir/termux-start.sh" || fail "installer backup did not preserve the previous helper"
grep -q 'old-manager' "$backup_dir/susctl" || fail "installer backup did not preserve the previous manager"
HOME="$INSTALL_HOME" SUS_HOME="$INSTALL_SUS" PREFIX="$INSTALL_PREFIX" bash "$ROOT/scripts/install-termux.sh" >"$TMP/install-again.out" 2>&1
grep -q 'live-binary-must-stay' "$INSTALL_SUS/sus-server" || fail "re-running installer modified the live SUS binary"
[[ -s "$INSTALL_SUS/manifest.json" ]] || fail "re-running installer removed the manifest"

echo "Termux helper lifecycle safety tests passed."
