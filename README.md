# Zeus TUI

A terminal companion for the Zeus desktop engine. Live mode uses the shipped `zeus` CLI and its authenticated local IPC. It connects to the desktop's profile by default, so both interfaces see the same jobs and files.

Current live features:

- View up to 100 recent jobs with actual states, saved bytes, transfer rates and completed hashes.
- Pause, resume or retry the selected download.
- Paste one HTTP(S) URL, review it and press Enter to submit it. Retries retain the same idempotency key.
- View up to 100 managed download files and their recorded hashes.
- View actual cloud delivery states and provider-confirmed bytes. Review cloud/browser approvals in the desktop or physical CLI terminal.

Use the desktop for full indexed search, file operations, storage analysis and natural-language agent tasks. The TUI's URL bar accepts a URL; it is not a natural-language agent. Connection failures are shown as errors. Simulated data appears only with the explicit `--demo` flag.

## Run with the desktop

Keep the Zeus desktop engine running. Place `zeus-tui.exe` beside the desktop's `zeus.exe`, or select the executable explicitly:

```powershell
.\zeus-tui.exe --cli 'C:\path\to\Zeus\zeus.exe'
```

For a portable installation or an isolated profile:

```powershell
.\zeus-tui.exe --cli 'D:\Zeus\zeus.exe' --desktop-home 'D:\Zeus\ZeusData'
```

`ZEUS_CLI`, `ZEUS_BIN_DIR` and `ZEUS_APP_HOME` are also supported. `--standalone` uses the ordinary CLI profile and its `ZEUS_*_DIR`/`ZEUS_PROFILE` environment instead of selecting the desktop. The old `--daemon-url` option is rejected because the daemon has no unauthenticated HTTP endpoint.

Controls: Tab or 1–3 switches views, j/k or arrow keys selects a row, Space pauses/resumes/retries a download, Ctrl+K opens URL entry, Enter submits a reviewed URL, Esc cancels a proposal, and q or Ctrl+C exits.

## Build and verify

Use Go 1.24.5 or newer. Point `GOCACHE`, `GOMODCACHE`, `GOPATH`, `GOTMPDIR`, `TEMP` and `TMP` at a build drive with sufficient space. The repair was tested with portable Go 1.27.3 and caches on `D:\verne-build\audit-zeus-tui`.

```text
go test ./...
go vet ./...
go build -trimpath -o bin/zeus-tui.exe ./cmd/zeus-tui
```

Client tests cover real wire formats, bounded responses, no simulated fallback, terminal-text sanitization, secret-free child environments, review binding and retry receipts. UI tests cover explicit disconnected/demo states and failed-submission reporting.

The opt-in `TestDesktopIntegration` runs through the sibling Zeus desktop's `apps/client/tests/acceptance/s14-tui.mjs` driver. It creates a fresh profile and loopback fixtures, then verifies shared desktop state, a saved PDF hash, file visibility, empty real cloud status, and pause/resume with a second complete hash. Its environment is deliberately confined to loopback fixture URLs. No real browser profile or account is used.

Organization repository: https://github.com/Vernesystems/zeus-tui (private; Actions disabled). The current repair is not yet an installed replacement release. Release and organization publication status is maintained in `A:\verne-handoff\2026-10-26\STATE-zeus.md`.
