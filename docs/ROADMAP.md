# Roadmap

## Foundation
- [x] Go HTTP service scaffold.
- [x] Health and version metadata endpoints.
- [x] Generic JSON-backed profile storage.
- [x] Android / Termux setup guide.
- [x] Evidence-based compatibility status policy.
- [x] Schema-versioned version manifest and validation.
- [x] Version API reads from the manifest instead of hardcoded records.
- [x] Initial unit and API test coverage.

## Next engineering stages
- [ ] Add version adapter interfaces and isolated adapter packages.
- [ ] Add schema-versioned player data and safe migrations.
- [ ] Add structured logging and graceful shutdown.
- [ ] Add authentication before any non-loopback deployment.
- [ ] Add a generic turn-based simulation test module, independent of proprietary game logic.
- [ ] Add integration fixtures for explicitly authorized test clients.
- [ ] Add CI to run gofmt, go vet, and go test on every change.

## Compatibility gate
A version can only be marked `tested` after a named client build passes repeatable integration tests. Until then it must remain `unsupported` or `experimental`.
