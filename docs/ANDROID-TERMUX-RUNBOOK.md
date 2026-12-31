# Native Termux runbook (Android ARM64)

This runbook targets a native Termux session on Android ARM64. Do not use the Linux/PRoot binary for this path. Cross-compilation is not a substitute for the device smoke test.

## 1. Build on the phone

From the repository directory in Termux:

```sh
mkdir -p "$HOME/sus"
go build -o "$HOME/sus/sus-server" ./cmd/server
cp scripts/termux-start.sh scripts/termux-stop.sh "$HOME/sus/"
chmod 700 "$HOME/sus/sus-server" "$HOME/sus/termux-start.sh" "$HOME/sus/termux-stop.sh"
```

The launcher keeps state, logs, the engine directory, and the control token under Termux's private home directory. Avoid placing the database or executable under shared storage such as `/sdcard`; shared-storage mounts may have execution or permission limitations.

## 2. Start and check

```sh
"$HOME/sus/termux-start.sh"
curl --fail http://127.0.0.1:8787/health
curl --fail http://127.0.0.1:8787/api/runtime
tail -n 80 "$HOME/sus/logs/sus.log"
```

The launcher checks that the binary is executable, creates private data/log/engine directories, creates a random 256-bit control token if one was not supplied, acquires a Termux wake lock when the command is installed, starts SUS with `nohup`, and waits for the local health endpoint. The token is saved with restrictive permissions at `$HOME/sus/control-token`; do not paste it into chats or share it.

To use authenticated instance-management APIs, read the token locally in Termux and provide it as an Authorization Bearer header. Do not expose the service beyond loopback.

## 3. Stop cleanly

```sh
"$HOME/sus/termux-stop.sh"
```

The stop helper verifies the PID against the configured SUS executable, sends SIGTERM, and waits up to 10 seconds for graceful shutdown. It deliberately does not send SIGKILL automatically. SUS then closes the instance processes it owns.

## 4. Android background settings

- In Android app settings, set Termux battery usage to **Unrestricted** (wording varies by Android/vendor).
- On Vivo/Funtouch OS, also enable the available background-running/auto-start permission for Termux if present.
- Keep Termux notifications enabled.
- For CPU-sleep resistance, install the matching Termux:API companion app from the same distribution source as Termux, then install its package with `pkg install termux-api`; the launch helper calls `termux-wake-lock` when available; it calls `termux-wake-lock` when available. A wake lock does not prevent Android from force-stopping the app or guarantee survival after reboot.
- Do not use Android's Force stop while SUS is hosting instances. Use the stop helper first.

## 5. What this does not guarantee

Android vendors may still terminate background processes under memory pressure or after force-stop/reboot. Boot auto-start is not configured. The scripts do not install game engines, bypass Android execution restrictions, or make arbitrary Linux binaries runnable on Android. Verify the target engine itself on-device before relying on it.
