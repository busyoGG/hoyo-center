# Native Go updater migration

## API

```go
engine, err := updater.New(root) // root must already exist
err = engine.Run(ctx, updater.Command{Operation: "availability", Code: "hyg"}, sink)
games, err := engine.List()
```

`Run` synchronously emits `Event`s (including progress and terminal results); errors are returned, not reported as successful results. A nil sink is allowed. Cancel with the supplied context; partial transfers, verified resources and install journals remain recoverable. Callbacks are serialized, including parallel downloads. `engine.Config` exposes resolved Root, Work, Spool, Temporary, Full, GamesFile, Region, SophonRegion, Threads and Backup. Config methods expose entries, directory and version. `engine.Catalog` exposes endpoints and HTTP Client for local testing; configure these before concurrent use. `Writing()` reports this engine's write-task occupancy.

Operations: `list`, `availability`, `check`, `apply`, `precheck`, `predownload`, `set-path`, `install-preview`, `install-apply`, `install-status`, `install-retry`, `repair-check`, `repair-apply`. Check/apply and precheck/predownload confirmation plans belong to one Engine. Install apply/retry requires the preview's PlanID and PlanDigest; persistent install and repair plans survive process restart. Run/list replays persisted completion receipts.

## Compatibility and safety

- Ported `model.rs`, `config.rs`, `manifest.rs`, `cache.rs`, `filesystem.rs`, `engine.rs` and relevant config/flows/recovery regressions. Preserves games.json/config.json keys and unknown game-entry fields, explicit external config.ini paths, backups, cache scoping, voice selection, version comparisons and install support/build gates.
- Sophon official branches/builds, zstd protobuf manifests, decoded checksums, duplicate/conflicting assets, contiguous chunk layouts and encryption rejection are implemented in-process. No Rust/Python/Go subprocess or sidecar. No new module dependencies.
- Reads/writes existing schema-1 packs/indexes (URL or MD5-URL entry keys), loose chunks, `full` packs/loose/partials, legacy root partials and SHA256 install spools. Pack trust uses size/inode/mtime/ctime; individual reused chunks always undergo decoded size/MD5 validation. Range retries handle ignored ranges, invalid ranges, interrupted bodies, oversized/corrupt partials and complete partial promotion. Network, reuse and acquired-byte progress are separately accounted without duplicate credit.
- Schema-1 legacy and schema-2 native install journals retain plan digest, identity checks, registration snapshots, publication/registration crash recovery and stale own-temp cleanup. Digest serialization uses recursively sorted keys, preserves uint64 integers and does not HTML-escape strings.
- Destination traversal uses pinned `os.Root` directories and no-follow opens, verified staged replacement and fsync. Publication uses Linux renameat2 NOREPLACE. All reusable source bytes are snapshotted before any destination replacement, preserving reordered chunks and cross-file swaps without retaining one descriptor per file. Repair leaves unlisted user files intact; fresh-install payload verification rejects unlisted foreign content.
- Update/set-path/install/repair operations share launch's XDG `hoyo-center/locks/<code>.lock` flock and reject the latest nonterminal/unknown session. Tests redirect XDG state into temporary directories. No Prefix handling.
- First-install gates intentionally match Rust: CN hyg 1.0.0 / MGbZdCUERe2N and hk4e 7.2.0 / asDgc67wRUeO, including required categories/files. This is not a claim that arbitrary future builds can be newly installed.

## Tests

All tests use temp directories and loopback HTTP only. The checked-in official hyg metadata snapshot is read offline; no game payload is fetched. Its complete manifest parses with expected per-category counts/checksums; preview validates available disk space without creating a destination. Synthetic local-HTTP tests exercise actual predownload/install/update/repair, cancellation/retry, concurrent writer/launch exclusion, external version backup, pack creation/reuse/invalidation, legacy resume sources, cross-file reuse and schema-1 crash states.

Validated:

- `GOFLAGS=-mod=mod go test ./internal/updater` — PASS
- `go test -mod=mod -race ./internal/updater` — PASS
- `go test -mod=mod -count=5 ./internal/updater` — PASS
- `go test -mod=mod -cover ./internal/updater` — PASS, 80.1% updater statement coverage
- `go vet -mod=mod ./internal/updater` — PASS

The repository's existing Rust `vendor/` triggers Go's automatic vendor mode; bare `go test ./internal/updater` fails inconsistent vendoring before compilation. Use `-mod=mod` / GOFLAGS as above; do not run go mod vendor over the Rust vendor tree. No GUI build was run for this work.

## Exact limits / differences

- Linux desktop only (os.Root/no-follow + statfs/stat metadata + renameat2); no mobile or Windows implementation. Atomic publication supports amd64, arm64, riscv64, loong64 and 386; other architectures return an unsupported-architecture error.
- The launch guard deliberately does not invoke systemd or rewrite launch session records to refresh stale active sessions. It conservatively blocks active/unknown records until the native launch manager resolves them, unlike Rust's inline require_idle refresh. Launch execution, profile/Prefix management and task orchestration wrappers are outside this package.
- No live official download, existing-user-data mutation, real installation or real game launch has been performed. Synthetic payload tests and official metadata parsing do not verify actual game startup/hot updates.

The zstd decoder in `zstd/` is the Go standard library's pure-Go `internal/zstd` implementation copied from the installed Go 1.27.4 toolchain; original copyright notices and BSD license are retained in `zstd/LICENSE`. It supports the unencrypted, dictionary-free streams supported by this updater; no cgo or external decoder is required.
