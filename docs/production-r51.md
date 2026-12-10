# Production checkpoint r51

This record accompanies the latest source snapshot available on 2026-12-10. The version records contain the production image name and digest, source archive digest, and selected verification state.

The service was running image `miaoyou/new-api:enterprise-kimi-dual-20261210-r51` with image digest `sha256:af722880b598755707f3d20408da14f66414749b8cfd714c7ebb843c4541804b`. The application container was restarted for this release. PostgreSQL stayed healthy and unchanged. The separate port 3002 supplier service was not modified.

The r51 source change extends Kimi reference-token counting and stream-usage handling to explicitly configured channels 11 and 20. Settlement continues to use upstream usage. Cross-channel retry is configured for one retry on HTTP 403, 429, 500, 502, and 503.

Verified after deployment: compose configuration, a targeted Go regression test, local and public `/api/status` responses (HTTP 200), PostgreSQL health, and the reference-count socket. The full customer acceptance report was not rerun. Full S4/X1/T1 protocol coverage and external image-URL counting remain unverified. With stream usage fields enabled, requests wait for final upstream usage before the first frame, which increases time to first token.

The r50 source archive SHA-256 is `3a5d40cc68b01d72cc81235ae3565633f8f5f1d466491cd703362be1c4d1daad`. The r51 source archive SHA-256 is `e8b93d39ae146879aa8187504399967180384877688c41d471711c7872814ab3`. The Linux amd64 compressed binary SHA-256 is recorded in `version-records/r51.json`.

The source repository does not contain production credentials, database dumps, or live request/response logs. Restore a source checkpoint with `git switch --detach r50` or another `rNN` tag. The tags identify archived source snapshots, not original upstream Git commit IDs.
