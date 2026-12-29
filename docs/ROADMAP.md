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
- [x] Pluggable adapter registry contract.
- [x] Generic player profile model for characters, equipment, and inventory.
- [x] Explicit player profile schema v1 to v2 migration and validation tests.
- [x] Typed player profile HTTP endpoints.
- [x] One-time pre-migration backup for legacy v1 player profiles.
- [x] GitHub Actions workflow for formatting, vet, and tests.

## Next engineering stages
- [ ] Add explicit restore/list endpoints for migration backups.
- [ ] Add structured logging and graceful shutdown.
- [ ] Add authentication and rate limits before any non-loopback deployment.
- [ ] Add a generic deterministic turn-based simulation test module, independent of proprietary game logic.
- [ ] Add integration fixtures for explicitly authorized test clients.
- [ ] Verify CI results and fix any build/test failures.
- [ ] Add a small browser-based admin dashboard after API behavior is stable.

## Compatibility gate
A version can only be marked `tested` after a named client build passes repeatable integration tests. Until then it must remain `unsupported` or `experimental`.
