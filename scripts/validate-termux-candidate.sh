#!/usr/bin/env bash
# Safely build and smoke-test the current PR in an isolated Git worktree.
# Does not modify the user's checkout or the installed SUS service.
set -euo pipefail
umask 077

ROOT="$(git rev-parse --show-toplevel 2>/dev/null)" || {
  echo "Run this script from inside the SUS Git repository." >&2
  exit 1
}
BRANCH="feature/instance-repository"
REF="refs/remotes/origin/$BRANCH"
TMP_ROOT="$(mktemp -d "$HOME/sus-pr3-validation.XXXXXX")"
WORKTREE="$TMP_ROOT/worktree"
CANDIDATE_HOME="$TMP_ROOT/candidate"
CANDIDATE_BIN="$CANDIDATE_HOME/sus-server"
CANDIDATE_ADDR="127.0.0.1:8799"
CANDIDATE_PID=""

cleanup() {
  if [[ -n "$CANDIDATE_PID" ]] && kill -0 "$CANDIDATE_PID" 2>/dev/null; then
    kill -TERM "$CANDIDATE_PID" 2>/dev/null || true
    for _ in {1..50}; do
      kill -0 "$CANDIDATE_PID" 2>/dev/null || break
      sleep 0.1
    done
    if kill -0 "$CANDIDATE_PID" 2>/dev/null; then
      echo "Candidate did not stop gracefully; terminating only candidate PID $CANDIDATE_PID." >&2
      kill -KILL "$CANDIDATE_PID" 2>/dev/null || true
    fi
    wait "$CANDIDATE_PID" 2>/dev/null || true
  fi
  if [[ -d "$WORKTREE" ]]; then
    git -C "$ROOT" worktree remove --force "$WORKTREE" >/dev/null 2>&1 || true
  fi
  if [[ ! -e "$WORKTREE" ]]; then
    rm -rf "$TMP_ROOT"
  else
    echo "Validation worktree remains at $WORKTREE; remove it manually only after inspection." >&2
  fi
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

command -v go >/dev/null 2>&1 || { echo "Go is required in Termux." >&2; exit 1; }
command -v git >/dev/null 2>&1 || { echo "Git is required." >&2; exit 1; }
command -v curl >/dev/null 2>&1 || { echo "curl is required; install with pkg install curl." >&2; exit 1; }
[[ "${GOOS:-$(go env GOOS)}" == "android" ]] || { echo "This validation must run in native Termux (GOOS=android)." >&2; exit 1; }
[[ "${GOARCH:-$(go env GOARCH)}" == "arm64" ]] || { echo "This script targets Android ARM64." >&2; exit 1; }

echo "[1/6] Checking the currently installed SUS service without changing it..."
production_was_healthy=0
if curl --silent --fail --max-time 2 "http://127.0.0.1:8787/health" >/dev/null; then
  production_was_healthy=1
  echo "Production SUS on 8787 is healthy."
else
  echo "No healthy production SUS detected on 8787; candidate checks will remain isolated."
fi

echo "[2/6] Fetching the PR branch and creating an isolated worktree..."
git -C "$ROOT" fetch --quiet origin "refs/heads/$BRANCH:$REF"
git -C "$ROOT" worktree add --quiet --detach "$WORKTREE" "$REF"
mkdir -p "$CANDIDATE_HOME/data" "$CANDIDATE_HOME/engines" "$CANDIDATE_HOME/logs"
cp "$WORKTREE/internal/versioning/manifest.json" "$CANDIDATE_HOME/manifest.json"
chmod 600 "$CANDIDATE_HOME/manifest.json"

echo "[3/6] Building the Android ARM64 candidate..."
(
  cd "$WORKTREE"
  GOOS=android GOARCH=arm64 go build -trimpath -o "$CANDIDATE_BIN" ./cmd/server
)
chmod 700 "$CANDIDATE_BIN"

echo "[4/6] Starting the candidate on isolated port 8799..."
TOKEN="$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')"
[[ "${#TOKEN}" -ge 32 ]] || { echo "Could not create a candidate control token." >&2; exit 1; }
nohup env \
  SUS_ADDR="$CANDIDATE_ADDR" \
  SUS_HOME="$CANDIDATE_HOME" \
  SUS_DATA_DIR="$CANDIDATE_HOME/data" \
  SUS_ENGINE_ROOT="$CANDIDATE_HOME/engines" \
  SUS_MANIFEST="$CANDIDATE_HOME/manifest.json" \
  SUS_CONTROL_TOKEN="$TOKEN" \
  "$CANDIDATE_BIN" >>"$CANDIDATE_HOME/logs/candidate.log" 2>&1 </dev/null &
CANDIDATE_PID=$!
ready=0
for _ in {1..40}; do
  if ! kill -0 "$CANDIDATE_PID" 2>/dev/null; then
    break
  fi
  if curl --silent --fail --max-time 1 "http://$CANDIDATE_ADDR/health" >/dev/null; then
    ready=1
    break
  fi
  sleep 0.25
done
if (( ! ready )); then
  echo "Candidate failed its health check. Candidate log follows:" >&2
  tail -n 80 "$CANDIDATE_HOME/logs/candidate.log" >&2 || true
  exit 1
fi

echo "[5/6] Checking Android runtime diagnostics and protected API routes..."
runtime_json="$(curl --silent --show-error --fail --max-time 3 "http://$CANDIDATE_ADDR/api/runtime")"
for expected in '"goos":"android"' '"goarch":"arm64"' '"class":"android-native"' '"termux":true'; do
  [[ "$runtime_json" == *"$expected"* ]] || {
    echo "Runtime diagnostics did not contain expected field $expected" >&2
    printf '%s\n' "$runtime_json" >&2
    exit 1
  }
done
auth_code="$(curl --silent --output /dev/null --write-out '%{http_code}' --max-time 3 "http://$CANDIDATE_ADDR/api/instances")"
[[ "$auth_code" == "401" ]] || { echo "Unauthenticated instance API returned $auth_code, expected 401." >&2; exit 1; }
instances_json="$(curl --silent --show-error --fail --max-time 3 -H "Authorization: Bearer $TOKEN" "http://$CANDIDATE_ADDR/api/instances")"
profiles_json="$(curl --silent --show-error --fail --max-time 3 -H "Authorization: Bearer $TOKEN" "http://$CANDIDATE_ADDR/api/engine-profiles")"
[[ "$instances_json" == *\"instances\"* ]] || { echo "Authenticated instance API did not return the expected instances object." >&2; exit 1; }
[[ "$profiles_json" == *\"engine_profiles\"* ]] || { echo "Authenticated engine-profile API did not return the expected engine_profiles object." >&2; exit 1; }
echo "Candidate health, Android ARM64 diagnostics, authentication, and read-only instance/profile APIs passed."

echo "[6/6] Stopping the candidate and verifying production service isolation..."
kill -TERM "$CANDIDATE_PID"
wait "$CANDIDATE_PID" || true
CANDIDATE_PID=""
if (( production_was_healthy )); then
  curl --silent --show-error --fail --max-time 3 "http://127.0.0.1:8787/health" >/dev/null
  echo "Production SUS on 8787 remained healthy."
fi
echo "PASS: isolated PR candidate smoke test completed. No production binary, token, or data was changed."
