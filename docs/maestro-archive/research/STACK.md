# Stack Research

## Summary
The working directory was verified as `/home/busyo/Dev/hoyo-updater` before inspection. This existing Linux desktop updater combines a Rust/GPUI interface, Python orchestration and JSON Lines bridge, and a Go download engine. Findings are based exclusively on local manifests, imports, launchers, and source inspection; no web research, tests, builds, installs, or downloads were performed. Versions below are declared dependency/toolchain requirements, not independently verified installed versions.

## Findings

### Detected languages and dependencies

| Layer | Detected stack | Local evidence |
|---|---|---|
| Desktop GUI | Rust, edition 2024; Cargo package `hoyo-updater-gui` version `0.1.0`, unpublished | `gui/Cargo.toml:1-5` |
| UI framework | GPUI pinned exactly to `0.2.2`; GPUI application/window/layout APIs used by the interface | `gui/Cargo.toml:8`; `gui/src/main.rs:1-4` |
| Rust serialization | Serde major version `1` with derive; serde_json major version `1`; deserializable event/game types | `gui/Cargo.toml:9-10`; `gui/src/main.rs:5,22-28,243-246` |
| Native compatibility dependency | libc pinned exactly to `0.2.186`; manifest comment attributes the pin to GPUI's xattr dependency requiring the removed ENOATTR alias | `gui/Cargo.toml:11-12` |
| Python runtime | `python3` executable; no exact interpreter version declared in inspected launch paths | `update.py:1`; `gui_bridge.py:1`; `gui/src/main.rs:225-228` |
| Python application dependencies | Standard library plus local module `update`; no third-party Python import detected in inspected Python files | `update.py:8-23`; `gui_bridge.py:3-11` |
| Download engine | Go module `hoyodown`, declaring Go `1.25` | `HoyoDown/go.mod:1-3` |
| Compression | `github.com/klauspost/compress v1.18.0`, specifically its zstd package | `HoyoDown/go.mod:5`; `HoyoDown/cmd/hoyodown/zstd.go:3-6` |
| Networking and wire data | Go standard-library `net/http` and `encoding/json` | `HoyoDown/cmd/hoyodown/main.go:3-12` |
| Desktop launch | Bash development launcher and freedesktop Desktop Entry invoking a local executable | `run-gui.sh:1-4`; `hoyo-updater.desktop:1-13` |

### Python import inventory

- `update.py:8-23`: `__future__.annotations`, `argparse`, `configparser`, `contextvars.ContextVar`, `collections.abc.Callable`, `json`, `math`, `os`, `re`, `shutil`, `subprocess`, `sys`, `collections.deque`, `datetime.datetime`, and `pathlib.Path`.
- `gui_bridge.py:3-11`: `__future__.annotations`, `argparse`, `contextlib.redirect_stdout`, `json`, `pathlib.Path`, `sys`, and local `update`.
- Python test imports use standard-library utilities such as `unittest`, `unittest.mock`, `tempfile`, `io`, and `contextlib`, plus local application modules; examples: `test_update.py:2-8`, `test_gui_bridge.py:2-9`, `test_progress.py:2-11`.
- No `requirements*`, `pyproject.toml`, or `Pipfile*` was found in the bounded workspace filename scan excluding `gui/target`. Thus Python's exact minimum supported version and dependency packaging policy remain unconfirmed; “stdlib-only imports observed” is not a runtime compatibility guarantee.

### Existing integration mechanisms

- **GUI to Python:** Rust starts `python3 -u gui_bridge.py`, passes an operation, sets the project working directory, and consumes piped stdout line by line with `serde_json`. This is subprocess-based JSON Lines integration, not an embedded Python interpreter or HTTP service (`gui/src/main.rs:219-246`). The bridge emits flushed JSON records with `json.dumps` (`gui_bridge.py:18-19`).
- **Python to Go:** Python resolves a configurable `hoyodown` binary path and invokes it using `subprocess.Popen` or `subprocess.run`; catalog commands return JSON parsed by Python (`update.py:43,99-125,148-157`).
- **Configuration and local data:** Python reads `config.json` and `games.json`, uses filesystem paths for logs/cache/staging, and imports `configparser` for INI handling (`update.py:11,25-44`). No database dependency is declared by either inspected native-language manifest.
- **Compression implementation:** Go provides both whole-buffer and streaming zstd decode helpers. The source describes the implementation as pure Go without a system libzstd/C-compiler requirement for that decoder; this does not establish the same property for the Rust GUI or the complete shipped application (`HoyoDown/cmd/hoyodown/zstd.go:9-20,32-38`).

### Build, launch, and test tooling detected—not executed

- `run-gui.sh:1-4` uses Bash strict mode and `cargo run --manifest-path .../gui/Cargo.toml`, passing the project root. This development launcher requires a Rust/Cargo environment.
- `hoyo-updater.desktop:8-10` instead targets the project-root `hoyo-updater-gui` executable using absolute local paths. These are distinct launch paths, not evidence that the binary matches current source.
- The README documents rebuilding the Go executable with `go build -o ../hoyodown ./cmd/hoyodown` after Go source changes (`README.md:65-66`). This command was not run.
- Rust dev/test profiles disable debug information (`gui/Cargo.toml:14-18`). Rust test modules exist (`gui/src/main.rs:6-11`); Python uses `unittest` (`test_update.py:5-6`); Go uses its native test convention (`HoyoDown/cmd/hoyodown/network_progress_test.go:15,65`). Their existence does not establish test success.

## Recommendations

1. Treat Rust/GPUI + Python + Go as the detected baseline for existing-codebase initialization, rather than proposing replacement stacks. The manifests and actual subprocess calls agree on these three runtime/build layers.
2. Preserve the distinction between exact pins (GPUI/libc), major-version dependency ranges (Serde/serde_json), the Go directive, and an unspecified Python runtime. These are different forms of version evidence, not verified installed versions.
3. When documenting prerequisites, separate source/development launch requirements from prebuilt-executable launch requirements. The current Bash and desktop launchers demonstrably take different paths.
4. Retain the libc pin's compatibility rationale as a source comment rather than presenting it as independently reproduced dependency analysis. No build or dependency-resolution verification was authorized.

## Open Questions

- What Python versions are officially supported? The inspected project declares `python3` but no exact minimum version.
- Which Rust toolchain and native Linux GUI development/runtime libraries are required in the intended environment? Edition 2024 is declared, but this inspection did not validate system prerequisites or installed tools.
- Are the project-root GUI and Go executables synchronized with current source? Their presence and launcher references do not prove provenance or freshness.
- Should development and packaged launch paths intentionally differ? This document records the existing distinction without making an implementation decision.
