# Native Termux runbook — Vivo V2118A / Android 14 / ARM64

This runbook is the primary deployment path for the currently tested phone: Vivo V2118A, Android 14, native Termux, ARM64, no root. Keep the server, data, logs, token, and engine files inside Termux's private home directory. Do not substitute a Linux/PRoot binary for this native Android build.

## 1. Build and install the phone scripts

From the repository directory in Termux:

```sh
mkdir -p "$HOME/sus"
go build -trimpath -o "$HOME/sus/sus-server" ./cmd/server
bash scripts/install-termux.sh
chmod 700 "$HOME/sus/sus-server"
```

The installer validates and syntax-checks each source file before changing the installation, stages the new helpers, and backs up any existing helper scripts, manager, and manifest under `$HOME/sus/backups/`. It does not stop SUS, replace the live server binary, or modify the API token/data. It is safe to re-run after pulling newer repository changes. Check the result with `susctl status`.

For lower storage I/O on phones, successful routine HTTP requests are not written to the access log; server errors and requests taking at least one second are retained for diagnosis. On the next safe start, a `sus.log` file at or above 2 MiB is rotated through three historical files (`sus.log.1` to `.3`). A single continuously running session can still exceed that threshold before its next restart, so check log size during extended debugging.

The stable installation layout is:

- `$HOME/sus/sus-server` — native Android ARM64 SUS executable.
- `$HOME/sus/data/` — persistent metadata and JSON store.
- `$HOME/sus/manifest.json` — version manifest loaded on every startup.
- `$HOME/sus/engines/` — preinstalled engine-profile directories.
- `$HOME/sus/logs/sus.log` — service log.
- `$HOME/sus/control-token` — private API token, generated on first start.
- `$HOME/sus/sus.pid` — managed service PID.
- `$HOME/sus/scripts/` — start, stop, read-only status, and update helpers.
- `$PREFIX/bin/susctl` — one-command service manager available on the Termux PATH.

Avoid shared storage such as `/sdcard` for executables, data, or engine files; Android shared-storage mounts can restrict execution and Unix permissions.

## 2. Start, inspect, and stop

The recommended everyday interface is the `susctl` command:

```sh
susctl start
susctl status
susctl logs
susctl stop
susctl restart
```

- `start` starts SUS and checks readiness.
- `status` performs read-only diagnostics.
- `logs` follows the last 80 log lines; use `susctl logs 200` for more context.
- `stop` requests a graceful stop and verifies process identity.
- `restart` performs the same safe stop followed by start. If the stop or identity check fails, the restart stops rather than force-killing anything.

The underlying helpers remain available directly at `$HOME/sus/scripts/`. The status helper checks the PID identity, health endpoint, runtime diagnostics, data filesystem capacity, engine-root directory, and (when the local token is available) the authenticated instance inventory. It never signals or restarts a process. A warning is not necessarily a failure; investigate any `[FAIL]` line before relying on the service.

Inspect recent logs:

```sh
tail -n 100 "$HOME/sus/logs/sus.log"
```

Stop gracefully:

```sh
"$HOME/sus/scripts/termux-stop.sh"
```

The start/stop helpers use a shared lifecycle lock and verify the executable identity through `/proc/<pid>/cmdline`. Stop sends SIGTERM and waits up to 10 seconds; it deliberately does not send SIGKILL automatically. SUS closes only child processes owned by its current process.

The start helper loads `$HOME/sus/manifest.json` by default (or the path supplied in `SUS_MANIFEST`) and refuses to start if it is missing. Copy the repository manifest during installation and refresh it when updating the application metadata. The start helper creates a random 256-bit token at `$HOME/sus/control-token` with restrictive permissions if no `SUS_CONTROL_TOKEN` is supplied. Keep it private; never paste it into chat, screenshots, or public issues. The management API is loopback-only and must not be exposed to a LAN or public network.


## 3. Verified binary update and automatic rollback

To update SUS without manually replacing the live executable, first place a **trusted native Android ARM64 candidate** in Termux private storage. The updater does not download files or infer trust from a filename; it requires the expected SHA-256 supplied by the operator.

The GitHub Actions workflow attaches a SHA-256 file to each platform build artifact. For this phone, use only the **`sus-android-arm64`** artifact from a successful workflow run for the exact commit you intend to install; do not use `sus-linux-arm64` (that binary targets Linux/PRoot, not native Android).

After downloading and extracting the artifact ZIP, copy both `sus-android-arm64` and `sus-android-arm64.sha256` into Termux private storage (for example, `$HOME/sus/`). From that directory, verify the downloaded binary:

```sh
cd "$HOME/sus"
sha256sum -c sus-android-arm64.sha256
chmod 700 sus-android-arm64
```

Only continue if the checksum command prints `sus-android-arm64: OK`. Then perform the update explicitly:

```sh
susctl update "$HOME/sus/sus-android-arm64" <64-character-sha256>
```

Replace the placeholder with the 64-character digest shown inside the matching `.sha256` file. The updater independently checks that digest again before stopping SUS, creates and verifies a timestamped backup, stages the candidate beside the live binary, gracefully stops SUS, atomically replaces the executable, and starts it with the normal health check. If the new binary fails startup/readiness, it attempts to stop it, restores the previous binary, and starts the previous version. It retains the three newest updater backups. Concurrent start/stop/restart operations are blocked while an update is in progress.

Do not run an update from an untrusted artifact. Keep the backup directory (`$HOME/sus/backups`) until the new version has been checked. The updater changes only the SUS executable; it does not migrate or rewrite application data. It deliberately does not force-kill a process if graceful shutdown fails.
## 4. Background operation on Vivo / Android 14

In Android Settings, open Termux's app settings and:

- Set battery usage to **Unrestricted** (the exact wording can vary).
- Enable any available Vivo/Funtouch OS background-running or auto-start permission for Termux.
- Keep Termux notifications enabled.
- Do not use Android **Force stop** while SUS is hosting instances. Use the graceful stop helper first.

If you install the matching Termux:API companion app from the same distribution source as Termux, then install its package with `pkg install termux-api`, the start helper can request a CPU wake lock. A wake lock does not prevent Android from force-stopping Termux, does not guarantee process survival under memory pressure, and does not provide boot auto-start.

Observed evidence on this phone includes multi-hour lock-screen/background survival checks and the instance lifecycle/recovery tests recorded in PR #3. A full device reboot test and a 30-minute continuous soak test have not yet been completed. Do not treat background survival as guaranteed.

## 5. Data backup and restore

For a consistent manual backup, stop SUS first:

```sh
"$HOME/sus/scripts/termux-stop.sh"
tar -czf "$HOME/sus-data-backup-$(date +%Y%m%d-%H%M%S).tar.gz" -C "$HOME/sus" data
"$HOME/sus/scripts/termux-start.sh"
```

Keep the backup in Termux private storage or copy it to a trusted location. The archive contains application data; protect it accordingly. This command backs up the SUS data directory only, not installed engines or the API token.

To restore, stop SUS, preserve the current data directory as a separate backup, extract the chosen archive into `$HOME/sus/`, verify that the extracted directory is `$HOME/sus/data`, and then start SUS. Never overwrite the live data directory while the server is running. Do not delete the original backup until the restored service and its records have been checked.

## 6. Engine hosting scope

The instance runtime requires an engine to be installed manually beneath `$HOME/sus/engines/<profile-id>/`. SUS does not download, extract, install, or patch engines. A profile must declare the correct `GOOS=android` and `GOARCH=arm64` for this phone, and the executable must have execute permission. Use the authenticated instance APIs documented in `docs/INSTANCE-REPOSITORY.md`.

If SUS itself is killed while an engine is running, that engine may remain alive as an orphan. On restart, SUS marks its old instance record `recovery_required` and refuses to claim ownership of the old PID. The operator must inspect and handle any surviving process separately. This conservative behavior was verified on the Vivo device.

## 7. Isolated candidate smoke test

From the existing repository checkout in Termux, run:

```sh
bash scripts/validate-termux-candidate.sh
```

The script fetches the current `feature/instance-repository` branch into a temporary detached Git worktree, builds a separate Android ARM64 candidate, and starts it on loopback port 8799 with temporary data, engine directories, manifest, and a newly generated private token. It checks health, Android/Termux runtime diagnostics, unauthenticated rejection, and authenticated read-only instance/profile endpoints. It then stops the candidate and removes its temporary worktree. It does not change the current checkout, the installed SUS binary, the production token, or production data. If the existing service on 8787 is healthy, it verifies that it remains healthy after the candidate test.

This is a control-plane smoke test, not a real engine compatibility or long-duration performance test. It requires Git, Go, and curl in native Termux and uses port 8799 temporarily.

## 8. What this runbook does not claim

This setup proves the tested SUS build and independent Demo Engine can run under native Termux on this specific Vivo Android 14 / ARM64 phone. It does not prove support for every Android device, arbitrary third-party engines, any real game client, or any proprietary game protocol. Android ABI cross-builds are not runtime tests. Boot auto-start, automatic crash restart, and full-device reboot recovery remain future work.
