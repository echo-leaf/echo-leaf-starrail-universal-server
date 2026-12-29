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
- [x] Backup listing and explicit restore endpoints.
- [x] Generic deterministic turn-based simulation module with strike, guard, and heal actions.
- [x] Structured JSON logging and graceful HTTP server shutdown.
- [x] Refuse non-loopback binds until authentication and TLS are implemented.
- [x] GitHub Actions workflow for Go formatting, vet, and tests.
- [x] Per-request IDs returned in X-Request-ID.
- [x] HTTP request logging with status, response size, and duration.
- [x] Panic recovery with generic client error response.
- [x] JSON write endpoints enforce application/json and a 1 MiB body limit.
- [x] Oversized JSON requests return HTTP 413; malformed JSON returns HTTP 400.

## Remaining implementation stages
- [ ] Authentication and authorization for trusted remote access.
- [ ] TLS configuration and rate limiting.
- [ ] Stronger storage durability: fsync, versioned envelope, corruption recovery, and backup rotation.
- [ ] Deterministic simulation extensions: effects, cooldowns, teams, battle state persistence, and replay fixtures.
- [ ] Adapter lifecycle, capability negotiation, and compatibility test harness.
- [ ] Integration fixtures for explicitly authorized test clients.
- [ ] Document and test an end-to-end Android Termux build on ARM64.
- [ ] Browser-based admin dashboard after API behavior is stable.

## Compatibility gate
A version can only be marked `tested` after a named client build passes repeatable integration tests. Until then it must remain `unsupported` or `experimental`. The current code is a generic server framework scaffold, not a playable private server.
