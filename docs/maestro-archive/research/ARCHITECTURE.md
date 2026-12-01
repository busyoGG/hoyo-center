# Architecture Research — Observed Local Flow

## Scope
- Verified working directory: `/home/busyo/Dev/hoyo-updater` (`pwd`). Static source inspection only; no web, tests, installs, downloads, or generated `target`/`chunks` inspection. References below are repository-relative.
- GUI → Python → Go is a subprocess chain; progress returns as newline-delimited JSON. This document describes source behavior, not verification of the existing compiled binaries.

## Process and Command Boundaries
| Boundary | Observed behavior | Evidence |
|---|---|---|
| Rust GUI | GPUI application; starts with `List`. Root comes from the first CLI argument or the parent of the compile-time Cargo manifest directory. | `gui/Cargo.toml:7-10`; `gui/src/main.rs:608-617,633-642` |
| GUI → Python | Runs `python3 -u <root>/gui_bridge.py <operation> [code]` with root as cwd; pipes stdout, discards stderr, closes stdin. | `gui/src/main.rs:219-239` |
| Python adapter | `list` emits configured games; other actions require exactly one matching game code. Availability emits release/predownload states. Checks use dry-run; apply/predownload do not. | `gui_bridge.py:58-93`; `gui_bridge.py:22-43` |
| Python orchestration | Loads configuration beside `update.py`; derives game list, Go binary, spool and temporary directories from it. Builds `sophon update/full` arguments. | `update.py:25-44,213-224` |
| Python → Go | For Sophon operations with a callback, sets `HOYODOWN_PROGRESS=1`, streams merged Go stdout/stderr, and forwards validated progress. Other invocations use captured output with a 30-second timeout. | `update.py:99-127` |

## JSON Progress Return Path
1. **Go producer:** operation context carries a mutex-protected reporter, enabled only by `HOYODOWN_PROGRESS=1`. JSON encoder writes one object per line to stdout. Base schema: `type="progress"`, `phase`, `completed`, `total`, `unit`; same-phase counts are clamped against regression, and non-forced emissions are throttled to 100 ms (`HoyoDown/cmd/hoyodown/progress.go:12-65`).
2. **Go measurements:** preparation emits unknown-total chunks; normal installation starts byte progress and increments decompressed bytes through asset workers. Network progress is separate and may interleave with installation (`HoyoDown/cmd/hoyodown/sophon.go:279-281,1168-1189,1213-1217`).
3. **Network schema:** download events add `speed_bps` and `reused_bytes`. Entries deduplicate chunk URLs, skip old-file chunks, seed completed/reused bytes from spool or partial files, and calculate speed from new transfers per reporting interval. Resume positions feed the same accounting; response reads increment transferred bytes (`HoyoDown/cmd/hoyodown/network_progress.go:34-68,70-109,119-150`; `HoyoDown/cmd/hoyodown/resume.go:70-80`).
4. **Python validation:** accepts only progress objects with phases `prepare/download/verify/install`, units `bytes/chunks`, nonnegative integer counts, and completed ≤ total when total is nonzero. Optional speed must be finite/nonnegative; reused bytes must be an integer within completed bytes. It returns only recognized fields (`update.py:69-96`).
5. **Python transport:** valid events go to a `ContextVar` callback; non-progress lines are retained in a bounded 1,000-line deque for output/logging and errors. The adapter captures its original stdout for flushed JSON emission while redirecting handler stdout to stderr, then resets the callback. Final result includes `ok`, detailed `message`, and `user_message`; exceptions become failure results (`update.py:66,103-135`; `gui_bridge.py:18-19,88-109`).
6. **Rust consumer:** parses stdout line-by-line into `Event`; validated progress updates an `Arc<Mutex<Option<Progress>>>`, while other events accumulate until process exit. Invalid JSON/schema lines flag the response as erroneous. Nonzero exit is accepted as a structured failure only when an event has `ok=false` (`gui/src/main.rs:36-51,115-138,240-266`).
7. **UI delivery:** a background worker owns the blocking subprocess read. A detached GUI task polls its latest progress and completion channel every 100 ms; intermediate samples can be overwritten rather than queued. Non-download events following download retain the download counters and set an activity label. Bar fraction uses bytes only; unknown totals/chunk units render zero fraction; speed is suppressed outside active download or after one second without a fresh sample (`gui/src/main.rs:140-155,210-217,351-373,592-600`).

## Game-Keyed Task State
- `Updater` owns `games`, selected index, `page_key`, and `HashMap<String, PageState>`. Each page contains availability, confirmation, status, progress, `busy`, `querying`, and active operation. Deref routes page-field access through `page_key`; selection changes that key to the game's code (`gui/src/main.rs:74-101,269-288`).
- Starting an operation captures `owner = page_key` and passes that code to Python. Progress and completion updates execute through `with_page(owner)`, which temporarily selects the owning page and restores the previously visible page. Thus switching games does not redirect an existing task's results to the newly selected game (`gui/src/main.rs:269-277,318-334,364-379`).
- Same-page non-availability work is blocked while busy. Availability uses a separate querying flag. Across all pages, `writing()` blocks a second apply or predownload while either is busy; checks and availability are not globally blocked (`gui/src/main.rs:279-307`). This guard is in-memory GUI state, not a cross-process filesystem lock.
- Check/precheck success creates an Apply/Predownload confirmation on the owner page; starting either write action requires that confirmation. Completion clears busy and zeros displayed speed but retains progress/active state. Apply updates the matching game's displayed version and triggers availability refresh; predownload disables its availability for the current session (`gui/src/main.rs:309-335,374-430`).
- Sidebar reads busy state by game code and permits switching games during background work. A selected page with no availability starts a query when its installation has no recorded error (`gui/src/main.rs:565-579`).
- Progress/result JSON carries no game code or task ID: ownership is supplied by each invocation's captured GUI owner and dedicated subprocess/channel, rather than payload routing (`gui/src/main.rs:36-51,318-323,351-375`; `gui_bridge.py:89,103`).

## Mutation and Cache Boundaries
- Formal update can execute a sequence of Go update commands, then writes the installed version and cleans spool/temp directories only after successful non-dry-run completion (`update.py:286-294`; `update.py:190-209`).
- Predownload adds `--branch predownload --cache-only` and returns without the formal-update version/cleanup path (`update.py:227-253`). Go dry-run exits before writes; cache-only branches into chunk caching instead of asset installation, verifying cached chunks as it proceeds (`HoyoDown/cmd/hoyodown/sophon.go:321-355`; `HoyoDown/cmd/hoyodown/cache_only.go:74-89`).

## Inspection Limits
- No runtime or binary/source parity validation was performed.
- `verify` is accepted by the Python/Rust progress contract; the inspected Go reporter call sites emit `prepare`, `download`, and `install`. Cached verification is observed as work, not a separate emitted verify phase (`update.py:76`; `gui/src/main.rs:118`; Go call sites cited above).
