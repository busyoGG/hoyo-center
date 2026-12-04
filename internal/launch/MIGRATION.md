# Go launch migration / integration contract

All implementation lives in `internal/launch`. No Rust bridge, Cargo invocation,
Rust binary, mobile support, GUI dependency, font override, or GUI shortcut entry
is used. The GUI must retain its system sans-serif font policy.

## Build/runtime requirements

Linux desktop, CGO enabled, C compiler, `pkg-config`, development packages for
**sqlite3** and **yaml-0.1** (libyaml). These are linked libraries, not subprocess
parsers. No Go module dependency or root file was changed.

Launching requires **systemd >=250**, a working user systemd manager/session bus,
cgroup v2, `systemd-run` and `systemctl` on PATH. Native tools are deliberately
used instead of a Rust helper or custom process-tree tracking. `dbus-monitor`
(system logind suspend events) and `notify-send` (headless notifications) are
optional. Missing either never disables launching. Runner/wrapper requirements
are checked when building the snapshot, without executing them.

## Main executable dispatch: required before GUI/single-instance initialization

```go
handled, code, err := launch.HandleArgs(os.Args[1:], defaultAbsoluteDataDir)
if handled {
    if err != nil { fmt.Fprintln(os.Stderr, err) }
    os.Exit(code)
}
// Normal GUI / desktop instance setup follows here.
```

Exact exported signatures:

```go
func HandleArgs(args []string, defaultData string) (handled bool, exitCode int, err error)
func Control(dir string) error
func ExecPart(dir, part string) (int, error)
func ParseRequest(args []string, defaultData string) (Request, error)
func (r Request) Resolve(s ProfileStore) (*Profile, error)
func (r Request) Run() error
func (r Request) RunWithManager(m *Manager) error
func Notify(game, message string)
```

Flags are preserved exactly:

* `--launch-control SESSION_DIR`: controller service, exits nonzero on error.
* `--launch-exec SESSION_DIR pre|dpi|game|post`: frozen command executor; propagate
  its exit code (errors with no code become 1).
* `--launch CODE [--profile ID] [--data-dir ABSOLUTE_DATA_DIR]`: headless launch,
  any order, duplicate/unknown/missing-value arguments rejected. No profile means
  resolve the stored default **at launch time**. Explicit empty profile is invalid.
  Reads existing application configuration if present; never creates game lists,
  cache, Prefix, or application defaults. Returns after controller activation.

The spawned executable is the current **Go executable**, or `Paths.Executable`
for an explicitly configured equivalent. It must implement the dispatch above.
Call `New` with the application's absolute data directory, not its config or
session directory. Constructors read profiles but do not create persistent files.

## Manager API

```go
func New(root string) (*Manager, error)
func NewWithPaths(root string, p Paths) (*Manager, error)
// Paths { Profiles string; State string; Executable string }

func (m *Manager) Profiles(code string) ([]Profile, error)
func (m *Manager) DefaultProfile(code string) (*Profile, error)
func (m *Manager) SaveProfile(p Profile) error
func (m *Manager) DeleteProfile(id string) error
func (m *Manager) SetDefault(code, id string) error
func (m *Manager) Start(code, profileID string) (*Session, error)
func (m *Manager) StartWithNotifications(code, profileID string, notify bool) (*Session, error)
func (m *Manager) Status(code string) (*Session, error)
func (m *Manager) Sessions() ([]Session, error)
func (m *Manager) Stop(code string) error
func (m *Manager) StopCleanup(code string) error
func (m *Manager) AcknowledgeUnknown(code string) error
func (m *Manager) Logs(code string) (string, error)
func (m *Manager) Playtime(code string) (Summary, error)
func Available() error
```

`Status`/`DefaultProfile` return nil without error when none exists. `Start` with
an empty profile ID uses the default. `Stop`, logs, status and cleanup operate on
the latest session for a game. `Sessions` returns all persisted states in creation
order without refreshing; `Status` checks controller liveness for the requested
game. Poll `Status` asynchronously (for example once a second); do not block the
GUI event thread on systemd or SQLite. Returned values are copies. Separate
processes and separate Manager objects share advisory file locks; colliding
operations return a busy error rather than waiting. Profile saves are locked,
atomic, private writes. Generate new editable profiles with `ScriptProfile(code)`;
for compatibility use that profile's ID and assign:

```go
p.Method = launch.Method{Kind: "compatibility", Compatibility: launch.NewCompatibility()}
```

`NewCompatibility` defaults to Wine, wait-for-pre=true and GAMEID=umu-default.
Use `Kind:"script"` and `Method.Script` for shell script mode. Scripts must be
executable files with a shebang, and are executed directly, not through `sh -c`.
All arguments/wrappers are argv arrays; no shell expansion occurs.

Supported codes: `hk4e`, `hkrpg`, `nap`, `bh3`, `hyg`.

## Persistence and compatibility

Defaults remain:

* `$XDG_CONFIG_HOME/hoyo-center/launch.json` (fallback
  `~/.config/hoyo-center/launch.json`). Version 1, original flattened method JSON,
  profile IDs, multiple profiles and per-game defaults are preserved.
* `$XDG_STATE_HOME/hoyo-center/{sessions,locks,playtime.sqlite3}` (fallback
  `~/.local/state/hoyo-center`). Session/snapshot JSON, unit names, markers,
  rotating stage logs, SQLite table/column names and stored timestamps match Rust.
* `NewWithPaths` explicitly relocates profile and state paths; use it in tests.
  A controller derives its history path from `STATE/sessions/ID`, exactly as Rust.

Profiles contain all original runner, executable, Prefix, argv, cwd, environment,
wrapper, gamescope, GameMode, MangoHud/file, DLL override, DPI and hook fields.
MangoHud's explicit file removes inherited inline `MANGOHUD_CONFIG`. DPI 48–768 is
applied through Wine/umu `reg.exe` before the game, without wrappers. Failed DPI
never starts the game. Building/importing only reads; actual DPI/Prefix writes
occur only after an explicit real launch, in the executor.

Sessions freeze the full environment and commands. Pre/game/post are distinct
transient `Type=exec`, `ExitType=cgroup`, `RemainAfterExit=yes` services with
`KillMode=control-group`; controller is another service. Descendants keep a stage
alive even after its initial process exits. Force stop SIGKILLs the entire game
and pre-hook cgroups, then normally allows post-cleanup. `StopCleanup` cancels the
post-hook separately. Unknown sessions stop all three stages and must be
acknowledged after confirming no managed process remains. Failed waited pre-hooks
prevent launch; failed nonwait hooks warn but let the game continue. Post-hook
environment receives `HOYO_CENTER_EXIT_REASON` and `HOYO_CENTER_EXIT_CODE`.
Controller loss after ten seconds marks active sessions unknown. Only the newest
nine finished sessions per game are retained when a new launch is created;
unknown and active sessions are not pruned.

As in Rust, arbitrary scripts and entry executables not matching the game's
canonical filename finish in **unknown**, because external/delegated game
processes cannot be tracked reliably. Do not silently acknowledge these in the UI.

`Logs` reads the last 128 KiB of each current/previous pre/dpi/game/post log plus
status, reason, and exit code. Rotation limit is 5 MiB per stage (plus one previous
file); stdout and stderr are drained concurrently, with no game-file source
handle retained.

## Discovery and import (preview only)

```go
func FindTool(name string) string // empty if absent
func IsExecutable(path string) bool
func DiscoverUmu() string
func UmuAt(pathEntry string, dirs []string) string
func DiscoverTools() []Tool
func DiscoverAt(steamRoots, extra []string, wine string) []Tool
func LibraryPaths(contents string) []string
func DiscoverLutris() []LutrisEntry
func DiscoverLutrisAt(input []string) []LutrisEntry
func ImportLutris(file, game string) (ImportPreview, error)
func ImportLutrisWithTools(file, game string, tools []Tool, umu string) (ImportPreview, error)
func SplitWords(s string) ([]string, error)
func ScriptCommand(path string) (Command, error)
func BuildSnapshot(p Profile) (Snapshot, error)
```

Discovery covers PATH Wine/umu, Steam native/Flatpak libraries and VDF paths,
Lutris native/Flatpak runners and umu runtime, UMU compatibility tool locations,
Heroic Proton tools, and XDG data roots. Canonical paths deduplicate results;
system Wine retains priority. No discovery invokes a discovered executable.

Lutris pga.db opens **read-only**. Native data/config and Flatpak data/config are
paired separately. DB display names win; missing YAML/missing config paths and
unsupported runners stay visible as errors. Unlisted YAML files are also shown.
Inherited system.yml, runners/wine.yml, game YAML merge recursively in that order.
Previews expose `Profile`, `Recognized`, `Unsupported`, `Missing`; the GUI must
show warnings and save only after user confirmation. Import never runs commands,
changes Lutris data, creates a Prefix, or automatically saves a launch profile.

## Playtime

```go
func (h History) Summary(game string) (Summary, error) // History{Path: ...}
func SplitLocal(start, end, duration int64, loc *time.Location) []Segment
func FormatTime(ms int64) string
func DateLabel(ms int64, offset int) string
func Today() time.Time
func MonthStart(t time.Time) time.Time
func ShiftMonth(t time.Time, n int) time.Time
func MonthDays(t time.Time) []*time.Time
func MonthLabel(t time.Time) string
func MonthKey(t time.Time) string
```

Summary contains `TotalMS`, `Days map[string]int64`, and `Records []Record`.
Records expose ID/profile/start/end/duration/status/partial/active and segments;
segments expose day/start/end/duration/saved timezone offset. Milliseconds are
used throughout. `MonthDays` is Monday-first with nil padding.

Statistics start only from the successful game-spawn marker, never hooks or DPI;
stop before cleanup. Linux CLOCK_MONOTONIC excludes suspend, CLOCK_BOOTTIME detects
missed sleep events, logind events explicitly pause/rebase intervals. Checkpoints
flush every 15s; monotonic compare-and-update makes replay idempotent. Process
identity and boot ID detect orphaned recordings, preserve committed time and mark
incomplete without inventing a tail. Read-only live projection is bounded to 15s.
Saved local-date segments and timezone offsets survive timezone changes; midnight
splitting handles DST. Clock discontinuities/missed suspend events mark partial.
Statistics failures are reported to stderr and never stop game execution.

## Shortcuts / desktop boundary

A backend-only `Shortcut` API retains safe .desktop quoting, percent escaping,
identity hashes, ownership markers, user-dirs desktop discovery and default/profile
binding. **Do not expose a shortcut-creation entry in the GUI.**

```go
func DiscoverLocations() Locations
func DesktopPath(contents, home string) string
func (s Shortcut) Name() string
func (s Shortcut) Filename() (string, error)
func (s Shortcut) Contents(icon string) (string, error)
func (s Shortcut) Create(loc Locations, menu, desktop bool, icon []byte) ([]ShortcutResult, error)
```

Desktop single-instance sockets, tray lifecycle and clickable GUI notifications
from `desktop.rs` belong to main/desktop integration, not this package. Initialize
those only after headless dispatch. This package's notifications are the original
bounded, non-actionable headless equivalent.

## Explicit differences / parity limits

1. systemd is driven via native CLI rather than Rust D-Bus. Unit/cgroup semantics
   are retained; CLI/bus availability errors include native diagnostics. Dollar
   signs are escaped against systemd ExecStart environment substitution. Native
   `notify-send`/`dbus-monitor` replace the optional headless D-Bus clients.
2. libyaml handles standard Lutris scalar/mapping/sequence configurations. In
   non-string environment values, compound YAML values are serialized as compact
   JSON (valid YAML) rather than serde_yaml's block formatting; exotic explicitly
   tagged YAML scalars and non-decimal numeric spellings can retain their textual
   spelling rather than serde_yaml's normalized representation. Ordinary Lutris
   strings, booleans, decimal numbers, DPI, inheritance and hooks are covered.
3. Headless config checking reads the existing JSON if present and requires an
   existing data directory. It does not instantiate Rust Config or resolve unused
   updater/cache options. No writes or cache initialization occur.
4. Full desktop/tray/single-instance/action-notification UI wiring is intentionally
   outside `internal/launch`; main must implement it and the flag dispatch above.

## Validation / safety

`GOFLAGS=-mod=readonly go test ./internal/launch` and the same command with `-race`
pass; `GOFLAGS=-mod=readonly go vet ./internal/launch` passes. The literal requested
`go test ./internal/launch` was also attempted; repository-wide inconsistent
vendoring blocks it before compilation. No root files were changed to fix that.
Tests use only temp paths, fake service management and an explicitly controlled
Go test subprocess for stdout/stderr/exit status. No real game, Wine/Proton/umu,
Prefix, shell script, user service, user config, Lutris DB or user cache was run or
modified. Live systemd/logind integration has not been exercised against a real
user manager during this task.
