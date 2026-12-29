# Android / Termux setup

This guide targets Android ARM64 without root. It assumes Termux is installed from a trusted current distribution.

## 1. Install Go

In Termux:

```sh
pkg update
pkg install golang git
```

If package configuration asks how to handle a modified configuration file, do not blindly overwrite it. Keep a backup and choose deliberately based on whether you customized that file.

## 2. Get the project

```sh
git clone https://github.com/echo-leaf/echo-leaf-starrail-universal-server.git
cd echo-leaf-starrail-universal-server
```

## 3. Test and run

```sh
go test ./...
go vet ./...
go run ./cmd/server
```

Open `http://127.0.0.1:8787/health` in the phone browser.

## 4. Optional build

```sh
go build -o sus ./cmd/server
./sus
```

The default data directory is `data`. Set `SUS_DATA_DIR` to choose another directory. The default bind address is loopback only (`127.0.0.1:8787`); do not expose the service to public networks without adding authentication, TLS, rate limiting, and appropriate access controls.

## 5. Player profile API smoke test

In a second Termux session while the server is running:

```sh
curl -X PUT http://127.0.0.1:8787/api/player-profiles/demo \
  -H 'Content-Type: application/json' \
  -d '{"schema_version":2,"id":"demo","level":1,"characters":[],"equipment":[],"inventory":[]}'
curl http://127.0.0.1:8787/api/player-profiles/demo
```

## Notes

- Root is not required.
- This is a generic development scaffold, not a game client or playable private server.
- Version 5.0 remains marked unsupported until a specific lawful test client/build passes integration tests.
