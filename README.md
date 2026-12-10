# New API Kimi dual-channel production source

Private source archive for the customized New API deployment. The current production source checkpoint is **r51**, deployed on 2026-12-10.

## History

Tags `r02` through `r51` correspond to every source archive available in the local delivery records. Each tag points to its archived source tree. The Git commits were reconstructed from these archives because the source bundles did not include their original `.git` directory. `docs/archive-manifest.csv` records each source archive SHA-256 and its production image metadata.

The r02 source uses `source2.tar.gz` because no `source2-r2.tar.gz` file exists. No r01 source archive was present in the workspace or referenced delivery package.

## Rollback and comparison

Use `git log --oneline --decorate` to review the checkpoints. Compare releases with `git diff r50 r51`. To inspect an earlier source version, use `git switch --detach r50`; return to current source with `git switch main`.

`docs/production-r51.md` records the latest production image, verified state, known acceptance gaps, and effect on stream latency. `version-records/` contains selected deployment metadata for each archived version.

The source archive preserves the upstream project license and notices. Review `LICENSE` and `NOTICE` before redistribution.
