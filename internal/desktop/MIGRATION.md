# Native desktop migration

## Integration surface

`desktop.New(root string) (*App,error)`, `desktop.Run(root string) error`, and
`(*App).Run() error` are implemented. `Run` must be called from the process's
main goroutine. New opens the Go updater against the existing root; it does not
reset game configuration or clear installation paths/cache. Root symlinks are
canonicalized for single-instance identity.

Exported `App` fields:
- `Root string`, `Engine *updater.Engine`, `Games []updater.Game`,
  `SelectedCode string`, `Window *mygo.Window`.
- `AddGameActions func(*ui.Context,string)` builds the launch row beneath title.
- `AddSidebar func(*ui.Context)` builds entries above the appearance control.
- `RenderPage func(*ui.Context,string) bool` replaces the updater page when true.
- `Blocked func(string) bool` blocks game-file mutation while a session runs.
- `OnSelect func(string)` and `OnReady func()` are main-thread hooks.

Exported methods:
- `Update(func())` marshals worker results to MyGo's main thread and invalidates.
- `SelectGame(string)` switches state without blocking or stealing another
  game's task. It starts read-only version/recovery lookups only while running.
- `Busy(string) bool`, `Notify(code,message string)`, `View(*ui.Context)`.
- `SuperellipsePath(ui.Rect,extent float32) *ui.Path`: true n=4 corners.

Main/feature agents added `features.go`, `launch_ui.go`, `account_ui.go`, and
`playtime_ui.go` concurrently. These are their integrations, not shell stubs.
`WireFeatures` attaches the hooks; root main.go is not owned by this shell task.

## Implemented shell/updater behavior

- Native MyGo UI only: no HTML, WebView, Python, Rust bridge or subprocess
  updater. All updater buttons call the actual Go Engine.Run operations.
- Embedded copies of every existing `gui/assets` file, with provenance JSON;
  original assets untouched. Left game icons + names + versions + task state,
  banner inside right card, Chinese labels. 48px n=4 panel corner masking and
  24px banner path clipping/masking; image fades under the title.
- Update and predownload cards above repair/install, explicit preparation and
  confirmation; cache-aware update confirmation. Independent per-game pages,
  scrolling, read-only async queries, generation guards rejecting stale
  availability after installation/path changes, shared-write serialization.
- Byte progress, network-only speed (zero after one second without a report),
  cache reuse, separate installation/verification activity, completion banners
  retained through switching and refresh. Worker events coalesced to 100ms.
- Repair check + explicit repair confirmation; existing game/parent directory
  chooser, first-install preview with all audio/categories and all filesystem
  space estimates, identity-bound confirmation and explicit recovery retry.
  Published-but-unregistered is never displayed as successful installation.
  Technical errors and internal state codes are not printed into the UI.
- Initial list restores persisted result notices. Existing successful receipts
  read for recovery do not overwrite later game versions/paths.
- Auto/light/dark preference compatible with `hoyo-center/appearance`; original
  dark palette and light mint selection. Popup expands using native transition;
  platform/desktop sans-serif resolved before render (fontconfig on Linux).
- Resident tray, close hides instead of canceling, single-instance reopen,
  task success/failure notifications with click-to-reopen. If tray support is
  unavailable, close minimizes rather than leaving an inaccessible hidden app.
  Quit with active tasks asks, cancels the context, waits off-main for completion,
  then quits. Network/disk operations and native file dialogs run off-main.

## Validation (temporary fixtures only)

- `go build -mod=mod ./internal/desktop` — passed.
- `go vet -mod=mod ./internal/desktop` — passed.
- `go test -mod=mod ./internal/desktop -count=1` — passed including concurrently
  integrated account/playtime/launch tests (transient account and typed-Prefix
  test failures while feature agents were editing; subsequent full suite and
  typed-Prefix isolated count=5 passed).
- `go test -mod=mod -race ./internal/desktop -run 'Test(Native|AvailabilityEpoch|InstallIdentity|ProgressStages|ThemePopup)' -count=1` — passed.
- Shell fixture tests: startup leaves games.json byte-identical; navigation
  retains owner/task/completion; updater cards precede installation; hook render;
  write gates; stale query guard; installation identity/retry/registered-only
  result; old receipt preservation; progress validation; popup modes/assets;
  superellipse geometry and font description parsing.
- Native headless rendered screenshots at `/tmp/hoyo-native-shell-fixture/`
  (`dark.png`, `light.png`). Regenerate with
  `HOYO_DESKTOP_TEST_SCREENSHOTS=<temporary-dir> go test -mod=mod ./internal/desktop -run TestThemePopupAndEmbeddedArt`.
- `-mod=mod` is necessary because the root's existing `vendor/` contains Rust
  sources rather than a synchronized Go modules vendor tree. No vendor changes.
- No real downloads, game launches, keyring access, installation/cache changes,
  deployment, commits, or root-main edits were performed by the shell task.

## Remaining gaps / platform caveats

- Go updater's final `internal/updater/MIGRATION.md` has been read; API matches
  this shell. Its current filesystem/launch-lock implementation is **Linux
  desktop only**. Cross-platform MyGo shell APIs do not make the complete
  application buildable for Windows/macOS until updater/launch support exists.
- Original screenshot-based circular full-window theme reveal is not ported;
  the native popup has expansion animation, theme changes directly.
- OS tray/notification/single-instance behavior is implemented from authoritative
  MyGo APIs but has not been manually validated on every desktop/platform.
  Linux tray requires AppIndicator as documented by MyGo; macOS notifications
  require a packaged app and user permission.
- No real game update/install/repair has been exercised intentionally. Engine
  parity and local HTTP fixture coverage belong to `internal/updater` migration.
- Normal request errors are shown as safe Chinese retry guidance, not detailed
  diagnostics. Shell does not add a diagnostic log viewer.
- Screenshot fixtures intentionally do not invoke launch/account initialization
  or native dialogs. Integrated launch/account page parity is documented by
  their respective agents, not asserted here.
