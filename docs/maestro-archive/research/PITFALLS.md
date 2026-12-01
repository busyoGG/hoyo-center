# Concerns Research: Existing Pitfalls and Invariants

## Summary
The inspected regression tests encode boundaries between resumable chunk transfer, structured progress, pre-download caching, and per-game GUI task state. The main pitfalls are interpreting pre-download as installation, accepting incomplete or corrupt cache data, conflating transferred and reused bytes, and applying background callbacks to the visible game. This document records only existing test assertions and their implications, not proposed hardening or implementation decisions. Evidence is static inspection of the files cited below; no tests, web research, installation, or downloads were performed.

## Findings

### 1. Progress is validated data, not arbitrary subprocess output
- A valid progress JSON object is accepted; technical text, arrays, boolean `completed`, completion exceeding total, an unknown phase, and a negative total are rejected (`test_progress.py:13-21`). Technical output must not become user-facing progress merely because it came from the backend.
- Negative, NaN, infinite, and boolean speeds are rejected. Reused bytes cannot be negative or exceed the fixture's completed byte count (`test_progress.py:23-28`). These tests establish concrete rejected inputs, not exhaustive coverage of every field combination.
- The subprocess streaming regression requires `HOYODOWN_PROGRESS=1`, flushes an event, and waits for a callback-created marker before exiting. `run_hoyo` must deliver the event while the process is alive and return only `done\n` as ordinary output (`test_progress.py:30-55`). Collecting progress only after process exit violates the tested contract.

### 2. Bridge JSON output and callback lifetime are separate invariants
- During redirected ordinary stdout, a mocked operation prints technical detail and emits progress through the callback. The bridge output must remain parseable line-by-line JSON, contain the progress event, and end with a result event (`test_progress.py:57-70`).
- The prior progress callback must be restored after both successful execution and a raised operation error; bridge failure returns status 1 (`test_progress.py:65-77`). Leaving a callback installed would violate the tested lifetime boundary.

### 3. Pre-download is cache-only, never a normal update fallback
- Precheck invokes `sophon update` from installed `3.3.0` to advertised `3.4.0`, selects `--branch predownload --cache-only`, includes `--dry-run`, and supplies no stdin data (`test_predownload.py:20-41`).
- Both precheck and actual pre-download must avoid `set_config_version` and `cleanup_downloads`, and preserve the config contents. Actual pre-download omits `--dry-run` and reports the retained spool location (`test_predownload.py:26-48`). “Completed” here is not evidence that the installed version changed.
- Missing pre-download availability must not fall back to the main release; an unsupported installed source version must not trigger a full download; an already-installed target must be rejected (`test_predownload.py:50-63`).
- Backend errors propagate rather than yielding success (`test_predownload.py:65-68`). Bridge `precheck` and `predownload` route to `predownload_game`, never `process_game`; only precheck sets dry-run. Unavailable pre-download returns a failed result and status 1 (`test_predownload.py:70-81`).

### 4. Cache-only argument and manifest identity rules matter
- The Go argument tests accept cache-only with an update on the pre-download branch, including dry-run and silent options, while rejecting cache-only update without that branch and cache-only full download (`HoyoDown/cmd/hoyodown/cache_only_test.go:22-34`). These are the tested combinations, not a complete parser specification.
- The source build uses the main branch, source-version tag, and main package identity. The target uses pre-download package identity and must omit the tag entirely, including removal of the fixture's stale tag (`HoyoDown/cmd/hoyodown/cache_only_test.go:37-67`).
- A target version mismatch must error; main-branch historical tag behavior remains unchanged (`HoyoDown/cmd/hoyodown/cache_only_test.go:69-82`). Mixing source and target query construction breaks an explicitly tested distinction.

### 5. Cache-only output isolation includes dry-run semantics
- The integration fixture checks both dry and actual cache-only runs against an existing game directory and an absent output directory. Existing `game.bin` and `config.ini` remain byte-identical, no additional game-directory entries appear, and neither the absent game directory nor temporary update directory is created (`HoyoDown/cmd/hoyodown/cache_only_test.go:223-295`).
- Dry-run still fetches build and manifest metadata, but requests no chunks and creates no spool directory. Actual runs reuse the cached chunk across the two output targets, producing only one chunk request (`HoyoDown/cmd/hoyodown/cache_only_test.go:297-309`). Dry-run therefore does not mean “no network requests”; its tested prohibition concerns chunk downloads and cache writes.

### 6. Resume must distinguish incomplete, ignored, invalid, and unsatisfiable ranges
- A response advertising ten bytes but delivering five must return an error. A subsequent attempt requests `Range: bytes=5-`, reconstructs the complete payload, and then reuses the completed cache without a third request (`HoyoDown/cmd/hoyodown/progress_resume_test.go:19-50`).
- When a server ignores the range and returns HTTP 200, the final content must be the full payload rather than an appended duplicate (`HoyoDown/cmd/hoyodown/progress_resume_test.go:53-68,118-122`).
- Wrong range start, end, total, body length, and truncated partial responses must error and must not be promoted to the final cache path (`HoyoDown/cmd/hoyodown/progress_resume_test.go:60-65,104-117`). For the truncated partial fixture, received bytes are preserved in `.part` as `abcdefg` (`HoyoDown/cmd/hoyodown/progress_resume_test.go:112-116`).
- HTTP 416 triggers one request without a Range header. A full fallback response succeeds, but a second 416 errors; both cases expect exactly two requests (`HoyoDown/cmd/hoyodown/progress_resume_test.go:66-84,104-106`). Treating 416 as completion or retrying indefinitely is outside this tested behavior.

### 7. Cache existence is not sufficient evidence of valid content
- Missing-chunk caching skips old-offset chunks, deduplicates repeated fresh chunks/assets, and reuses the spool on a second invocation. A later normal `streamChunk` uses that same spool without another request (`HoyoDown/cmd/hoyodown/cache_only_test.go:90-128`).
- Preexisting cache entries with bad hashes, short or long data, incorrect decompressed hashes, or invalid zstd data must fail validation and be removed rather than silently repaired in that call. Valid compressed data remains cached (`HoyoDown/cmd/hoyodown/cache_only_test.go:131-178`).
- A fresh HTTP 503 must fail and leave the fixture's cache directory empty (`HoyoDown/cmd/hoyodown/cache_only_test.go:183-197`). This is distinct from the resume tests, which intentionally retain useful partial bytes after truncation.

### 8. Progress denominators, reuse, and retries must not be conflated
- Duplicate assets in cache-missing processing produce a three-byte denominator, not six, and finish at three of three on both passes. Installed bytes reused during installation count toward the uncompressed install denominator, with install events starting at zero and ending at three of three (`HoyoDown/cmd/hoyodown/progress_resume_test.go:146-184`).
- Network progress is byte-weighted: a cached two-byte chunk plus a live ten-byte chunk totals twelve bytes even with duplicate assets. The fixture requires intermediate progress, positive speed, no completion beyond total, and exactly two reused bytes (`HoyoDown/cmd/hoyodown/network_progress_test.go:15-63`).
- Same-session retry/resume positions must not be reported as cache reuse, and resetting a transfer to zero then transferring ten bytes must not overcount its completed position (`HoyoDown/cmd/hoyodown/network_progress_test.go:65-78`).
- Progress is disabled by default; calling through the nil reporter is exercised. Enabling progress creates a reporter, and wrapping an existing progress context must retain the same reporter (`HoyoDown/cmd/hoyodown/progress_resume_test.go:187-202`).
- Concurrent emitters must leave decodable events with non-regressing completed counters and the explicit final completion. The fixture expects 52 events from its initial, concurrent, and final forced emits (`HoyoDown/cmd/hoyodown/progress_resume_test.go:203-220`). That exact count is fixture-specific, not a general promise of unthrottled reporting.

### 9. GUI task ownership follows the game, not the selected page
- Switching from busy game `a` to game `b` exposes `b`'s separate state. A callback scoped with `with_page("a", ...)` updates `a` without changing the selected game, visible status, or visible confirmation. Returning to `a` restores its updated status and confirmation (`gui/src/task_state_tests.rs:30-52`).
- Progress arriving for background game `a` must not replace visible game `b`'s progress; switching back reveals `a`'s completed count (`gui/src/task_state_tests.rs:75-86`).
- An active apply permits an availability query but not a second apply; an already-running query prevents another availability query. On another game, availability/check/precheck are allowed, but apply/pre-download remain blocked until the original busy operation is cleared (`gui/src/task_state_tests.rs:54-73`). Per-page task state must therefore not erase the cross-game write serialization boundary demonstrated by these tests.

## Recommendations
1. Treat the cited assertions as the existing regression checklist when changing pre-download, resume, progress, or GUI task handling; do not interpret this document as a request for new behavior.
2. Keep the existing semantic distinctions explicit when interpreting results: pre-download versus install, metadata precheck versus offline execution, partial spool versus valid completed cache, network bytes versus reused bytes, and selected page versus task owner.
3. Preserve failure meanings in the tests: rejected availability/version combinations, backend errors, corrupt cache, invalid ranges, and repeated 416 responses do not become successful completion.

## Open Questions
- Runtime pass/fail status is unverified: the task prohibited executing tests.
- The cited tests establish their specific fixtures and asserted boundaries; they do not alone establish behavior for every HTTP server response, cancellation scenario, or GUI operation combination. No additional behavior is inferred here.
