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
if HOME="$HOME" SUS_HOME="$SUS_HOME" SUS_BIN="$SUS_BIN" PATH="$FAKE_BIN_DIR:$PATH" bash "$ROOT/scripts/termux-start.sh" >"$TMP/start-false-health.out" 2>&1; then
  fail "start helper reported ready after its launched process exited"
fi
grep -q "launched SUS process exited or changed identity" "$TMP/start-false-health.out" || { cat "$TMP/start-false-health.out" >&2; fail "start helper did not reject an unrelated healthy endpoint"; }
[[ ! -e "$SUS_HOME/sus.pid" ]] || fail "start helper retained PID file for an exited child"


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

echo "Termux helper lifecycle safety tests passed."
