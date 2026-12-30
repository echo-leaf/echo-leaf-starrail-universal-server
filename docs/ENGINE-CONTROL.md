# Local engine control API

SUS can supervise one external executable supplied by the operator. No game server, game assets, client patch, or proprietary protocol implementation is bundled.

## Configuration

Set these environment variables before starting SUS:

- `SUS_ENGINE_PATH`: path to an executable file.
- `SUS_ENGINE_ARGS_JSON`: optional JSON array of arguments, for example `["--config","server.json"]`. Arguments are passed directly; no shell is invoked.
- `SUS_ENGINE_DIR`: optional working directory.
- `SUS_CONTROL_TOKEN`: required for all profile and engine-control APIs, whether or not an engine is configured. It must contain at least 32 characters. Use a random secret and do not paste it into issue reports or screenshots.

The HTTP listener remains loopback-only and rejects non-loopback bind addresses. Keep the token private even on a shared device. SUS never returns the configured token.

## Endpoints

All profile and engine-control endpoints require `Authorization: Bearer <SUS_CONTROL_TOKEN>`. This includes `/api/profiles/*`, `/api/player-profiles/*`, and `/api/admin/store/restore`.

| Method | Path | Purpose |
|---|---|---|
| POST | `/api/profiles` | Create a generic profile |
| GET | `/api/profiles/{id}` | Read a generic profile |
| PUT | `/api/player-profiles/{id}` | Create or update a typed player profile |
| GET | `/api/player-profiles/{id}` | Read a typed player profile |
| GET | `/api/player-profiles/{id}/backups` | List player-profile backups |
| POST | `/api/player-profiles/{id}/restore` | Restore a player-profile backup |
| POST | `/api/admin/store/restore` | Restore the last known-good profile store (explicit confirmation required) |
| GET | `/api/engine/status` | Process state, PID, start time, exit code and bounded log tail |
| POST | `/api/engine/start` | Start the configured executable |
| POST | `/api/engine/stop` | Stop it gracefully, then kill after the timeout |
| POST | `/api/engine/restart` | Stop and start it again |

The server refuses to start if the token is missing or shorter than 32 characters. A wrong or missing bearer token returns 401. A valid token does not configure an engine; engine requests return 503 until `SUS_ENGINE_PATH` points to a valid executable.

## Security and operational limits

- Only configure software you are authorized to run and whose license permits your use.
- Do not expose this API to the public internet. Remote management needs a separately reviewed TLS/authentication design.
- The engine process inherits the SUS process environment. Do not place unrelated secrets in that environment.
- The supervisor captures only a bounded tail of stdout/stderr; logs may contain sensitive engine output.
- Android may suspend or kill background processes. This API does not guarantee daemon-like uptime or support on every Android vendor build.
- Successful process start proves only that an executable launched. It does not prove game-client compatibility.
