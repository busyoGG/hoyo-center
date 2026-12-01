# Features Research

## Summary
This is a static capability inventory of `gui_bridge.py`, `update.py`, and `gui/src/main.rs`, not a roadmap or a runtime validation report. The working directory was verified as `/home/busyo/Dev/hoyo-updater` before inspecting those files. Verified source behavior includes configured-game listing, released-version updates, cache-only predownload delegation, explicit GUI confirmation, per-game task state, and structured progress presentation. Actual download/install correctness, available games, and platform support remain unknown because no web research, tests, installation, downloads, or external implementation inspection were performed.

## Evidence and Verification Scope
- **Verified** means an explicit implementation or control path exists in the three inspected source files; it does not mean that path was executed successfully.
- **Delegated / unknown** means these files invoke another component or describe a guarantee without establishing that component's behavior.
- All `file:line` references below are relative to `/home/busyo/Dev/hoyo-updater`.
- Configuration files, the HoyoDown implementation/binary, dependencies, and test modules were not inspected. No particular game roster or installed version is established by this inventory.

## Findings

### Configured installations and version discovery — verified
- The backend reads optional `config.json`, with defaults for regions, work directories, game-list location, downloader path, and scratch directories (`update.py:25-44`). The game list comes from the configured JSON file; there is no fixed supported-game roster in these inspected paths.
- Installed versions are read from `[General] game_version` in the supplied INI path (`update.py:139-144`). The bridge lists each configured game's code, name, directory, configuration path, version or per-entry error, and configured thread count (`gui_bridge.py:61-74`).
- The GUI consumes code, name, version, and error, but its `Game` structure does not consume directory/configuration fields or expose a thread setting (`gui/src/main.rs:22-28`, `gui/src/main.rs:36-52`).
- The GUI starts by listing games, selects an entry, and automatically queries availability for a readable installation (`gui/src/main.rs:388-394`, `gui/src/main.rs:633-642`). Its sidebar shows installed versions and a running-task marker (`gui/src/main.rs:565-580`).
- Installation paths must already be configured. No path editor or installation-discovery action is present in the inspected GUI rendering (`gui/src/main.rs:558-605`); absent files lead to configuration guidance (`gui/src/main.rs:468-487`).

### Separate released and upcoming-version availability — verified
- Catalog retrieval invokes `hoyodown game CODE --region REGION --json`; released candidates are filtered to Sophon/main (`update.py:156-163`). The bridge separately filters Sophon/predownload candidates (`gui_bridge.py:22-28`).
- Availability chooses the first candidate in each filtered list. It compares dot-separated integer version tuples, disables operations when the installed version is equal/newer, and requires an `update_from` match for predownload (`gui_bridge.py:29-43`). Catalog ordering and nonnumeric version handling are not validated here.
- The GUI presents separate release and predownload cards with target version, availability title, explanation, and operation-specific action (`gui/src/main.rs:455-554`). A manual refresh button invokes availability again (`gui/src/main.rs:604`).
- Release availability is not proof that an update route will work: it is based on catalog/version comparison rather than executing a downloader precheck (`gui_bridge.py:22-43`).

### Incremental released-game updates — verified orchestration; downloader behavior unknown
- The updater rejects missing installation/config paths by returning a skip message, reads the installed version, resolves a game ID, and loads versions (`update.py:256-267`). Game ID lookup is delegated to `hoyodown game --region ... --json` (`update.py:147-153`).
- Update routing performs breadth-first traversal of official `update_from` edges toward the first main candidate. An already-matching version gives an empty route; missing main candidates give no route. If no graph route is found, it attempts a direct current-to-target update rather than declaring the route unsupported (`update.py:166-187`).
- Each route edge invokes `hoyodown sophon update` against the installation directory; successful non-dry execution updates the INI version and cleans scratch directories (`update.py:286-294`). Actual patch compatibility, validation, and installation mechanics are delegated to HoyoDown.
- Configuration backup defaults to enabled, uses an adjacent `.bak` file, requires exactly one matching `game_version=` line, and writes the replacement version (`update.py:201-210`). This is a configuration backup, not a demonstrated game-file rollback mechanism.

### Full-package update option — verified CLI-only path
- CLI `--full` selects the full-package branch only when the computed route is exactly one current-to-latest edge (`update.py:275-284`, `update.py:299-300`). It does not unconditionally override a multi-edge or already-current route.
- That branch downloads to a full-package staging directory, copies the resulting tree over the existing installation, updates the configuration version, and cleans scratch directories after success (`update.py:275-284`).
- GUI bridge operations always construct arguments with `full=False`; the GUI does not expose this option (`gui_bridge.py:86-87`).

### Predownload to cache — verified delegation and guards; cache semantics unknown
- Predownload requires an existing config and installation directory, a Sophon/predownload catalog entry, a different target version, and an `update_from` match (`update.py:227-243`). It then issues a Sophon update with `--branch predownload --cache-only` (`update.py:244-248`).
- This Python path does not call `set_config_version` or cleanup after predownload, and returns a cache-directory message (`update.py:249-253`). The guarantee that game files remain untouched depends on HoyoDown honoring `--cache-only`; that implementation was not inspected.
- After a successful GUI predownload, the current page is marked unavailable for another predownload with a completion explanation. That state is explicitly described as current-session state, not persisted cache inventory (`gui/src/main.rs:410-414`). Manual availability refresh replaces it with newly fetched catalog state (`gui/src/main.rs:336-339`, `gui/src/main.rs:396-398`, `gui/src/main.rs:604`).

### Prechecks and explicit confirmation — verified
- CLI defaults to dry-run; `--apply` enables writes. CLI can filter by game, set thread count, request silent operation, or request predownload; combining predownload with full mode is rejected (`update.py:297-308`). It iterates selected games and catches exceptions per game (`update.py:317-336`).
- The bridge maps `check`/`precheck` to dry-run and `apply`/`predownload` to execution, delegating to the released-update or predownload handler accordingly (`gui_bridge.py:76-95`). Dry-run is passed as a HoyoDown flag (`update.py:213-224`); no runtime no-write guarantee was tested.
- Successful GUI checks set a pending apply/predownload confirmation. Execution refuses to start without the matching confirmation state (`gui/src/main.rs:309-317`, `gui/src/main.rs:400-405`). Confirmation copy warns about game-file changes or cache disk usage, and offers cancellation of the pending confirmation (`gui/src/main.rs:586-591`).
- This cancel control clears pending confirmation; no active-process cancel/pause action appears in the inspected operation enum or UI (`gui/src/main.rs:53-71`, `gui/src/main.rs:586-605`).

### Per-game background task state and write exclusion — verified within one GUI process
- Pages are keyed by game code and preserve querying/busy flags, availability, confirmation, status, progress, and active operation (`gui/src/main.rs:74-101`, `gui/src/main.rs:269-288`).
- Bridge work runs on a background executor. Progress and results are routed back to the owning page even when another page is visible; the GUI polls every 100 ms (`gui/src/main.rs:323-324`, `gui/src/main.rs:351-375`). Switching games is still offered during a task (`gui/src/main.rs:565-580`).
- A page cannot start another ordinary task while busy. Apply/predownload are additionally blocked while any page has an active writer; availability queries use a separate querying guard (`gui/src/main.rs:279-307`). This is in-memory GUI gating, not evidence of filesystem locking across independent GUI/CLI processes.
- Successful apply updates the displayed version from the release version captured at task start and triggers availability refresh; it does not reread the installed INI at that point (`gui/src/main.rs:324`, `gui/src/main.rs:406-409`).

### Structured progress and user-facing feedback — verified consumers; event production unknown
- With a callback and a Sophon command, Python enables `HOYODOWN_PROGRESS`, reads merged subprocess output, forwards valid progress events, and retains up to 1,000 non-progress lines (`update.py:99-123`). Other calls use captured output and a 30-second timeout (`update.py:124-127`); the streaming path has no explicit timeout in these lines.
- Accepted event phases are prepare/download/verify/install, units are bytes/chunks, and numeric fields are checked for nonnegative values, finite speed, and valid totals/reuse (`update.py:69-96`, `gui/src/main.rs:114-138`). Actual event emission by HoyoDown is unknown.
- The GUI renders byte-based percentage, transferred/total sizes, download speed, and reused-cache bytes. Unknown totals and chunk units receive non-percentage text, and the bar fraction remains zero for those cases (`gui/src/main.rs:140-196`).
- After a download event, non-download phases become an activity label while preserving the preceding download progress. Speed is zero outside download activity or when its event is more than one second old (`gui/src/main.rs:147-155`, `gui/src/main.rs:210-218`).
- GUI progress cards and status messages distinguish update from predownload; completion zeroes retained progress speed rather than clearing the entire card (`gui/src/main.rs:376-380`, `gui/src/main.rs:592-605`).

### Bridge protocol, errors, logging, and scratch lifecycle — verified with limits
- Communication uses flushed JSON Lines; handler output is redirected to stderr while events retain the stdout stream (`gui_bridge.py:18-19`, `gui_bridge.py:88-103`). Rust starts `python3 -u gui_bridge.py`, discards stderr, parses stdout, and converts malformed/absent results or startup failures to user-facing errors (`gui/src/main.rs:219-266`).
- The bridge converts missing-path/no-version return suffixes to failed results, emits operation-specific success text, and logs caught exceptions with friendly user messages (`gui_bridge.py:14-15`, `gui_bridge.py:46-55`, `gui_bridge.py:96-109`). CLI skip/no-version return strings are not exceptions, so those alone do not set its `failed` flag (`update.py:260-273`, `update.py:327-336`).
- Logs append to `LOGS/update.log`; command/output logging applies ID redaction. Known IDs come from matching local Go source strings and game-catalog results (`update.py:46-63`, `update.py:128-135`, `update.py:147-149`). This is targeted ID replacement, not evidence of comprehensive secret/path redaction.
- Scratch paths are configured and passed through environment variables. Successful released updates remove/recreate spool and update-temp directories, with optional full-package scratch cleanup (`update.py:37-43`, `update.py:99-102`, `update.py:190-198`, `update.py:283`, `update.py:290-292`). Failure paths do not call that cleanup; resumability/cache validation remains delegated and unknown.
- The configuration backup implementation writes beside the game configuration (`update.py:203-204`), despite the module header's broader statement about backups staying under workDir (`update.py:2-6`).

## Unknowns and Boundaries
- Real catalog contents, supported game/region combinations, downloader availability, network behavior, and end-to-end success were not verified.
- Cache reuse, interrupted-download recovery, cache-only nonmutation, file verification, disk-space handling, and patch/full-install integrity cannot be established from these orchestration/UI files alone.
- No game launch, fresh-install workflow, account login, active-task pause/cancel, game-process detection, or rollback action is exposed by the inspected GUI operation set/rendering (`gui/src/main.rs:53-71`, `gui/src/main.rs:558-605`). This is scoped absence, not a claim about every repository file. The exit-game text is a warning, not evidence of enforcement (`gui/src/main.rs:587`).
- GUI compilation, desktop/GPU compatibility, actual responsiveness, visual layout, and runtime subprocess/window-close lifecycle were not tested. Window defaults are implemented as 1120×800 with a 1000×740 minimum (`gui/src/main.rs:618-648`), not a verified platform-support matrix.
