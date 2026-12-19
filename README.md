<div align="center">

# Zeus TUI

**A keyboard-first terminal companion for the [Zeus](https://zeus-site-bay.vercel.app) desktop download engine.**

[![Go](https://img.shields.io/badge/Go-1.25%2B-00ADD8)](go.mod)
[![UI](https://img.shields.io/badge/UI-Bubble%20Tea%20%2B%20Lip%20Gloss-1d56a8)](internal/ui)
[![Zeus Engine](https://img.shields.io/badge/engine-zeus--core-106938)](https://github.com/Vernesystems/zeus-core)
[![Releases](https://img.shields.io/badge/Zeus%20Desktop-v0.1.0--alpha.3-5a636e)](https://github.com/Vernesystems/zeus-releases/releases)

[Website](https://zeus-site-bay.vercel.app) · [Desktop Releases](https://github.com/Vernesystems/zeus-releases/releases) · [zeus-core Engine](https://github.com/Vernesystems/zeus-core)

<br />

<table>
  <tr>
    <td width="50%">
      <img alt="Zeus TUI active segmented downloads view with 4-worker range chunk bars" src="docs/screenshots/zeus-tui-downloads.png" />
      <p align="center"><sub><b>Downloads View</b> — live transfer states, parallel range worker progress bars, speeds, and controls</sub></p>
    </td>
    <td width="50%">
      <img alt="Zeus TUI managed files view showing recorded file hashes and metadata" src="docs/screenshots/zeus-tui-files.png" />
      <p align="center"><sub><b>Managed Files View</b> — recorded SHA-256 digests, saved sizes, origins, and artifact status</sub></p>
    </td>
  </tr>
</table>

</div>

---

Live mode communicates through the shipped `zeus` CLI and its authenticated local IPC. By default it attaches to the Zeus desktop profile so both interfaces stay in lockstep on the exact same jobs and files.

## Live Capabilities & Boundaries

- **Downloads (`1`):** Inspect up to 100 recent jobs with real states, saved bytes, transfer rates, parallel segment progress, and verified hashes. Pause, resume, or retry the selected job.
- **URL Submission (`Ctrl+K`):** Paste an HTTP(S) URL, review the parsed target, and press `Enter` to submit. Retries preserve the same idempotency key.
- **Managed Files (`2`):** Inspect up to 100 managed downloads and their recorded SHA-256 digests.
- **Cloud Delivery (`3`):** View real cloud delivery states and provider-confirmed bytes. Cloud and browser consent approvals are reviewed on a trust surface (the Zeus desktop app or physical CLI terminal).

> **Honest boundaries:** Use Zeus Desktop for full indexed search, file management, storage analysis, and natural-language agent tasks. The TUI URL bar accepts direct HTTP(S) URLs — it is not a natural-language prompt. Connection errors are surfaced directly; simulated preview data appears **only** when launched with `--demo`.

---

## Run with Zeus Desktop

Keep the Zeus desktop engine running. Place `zeus-tui` beside the desktop's `zeus` executable, or pass the path explicitly:

```powershell
# Attached to the default Zeus desktop profile
.\zeus-tui.exe --cli 'C:\path\to\Zeus\zeus.exe'

# Portable installation or isolated profile
.\zeus-tui.exe --cli 'D:\Zeus\zeus.exe' --desktop-home 'D:\Zeus\ZeusData'

# Standalone CLI profile (uses ZEUS_*_DIR / ZEUS_PROFILE)
.\zeus-tui.exe --standalone

# Offline simulated UI preview
.\zeus-tui.exe --demo
```

Environment variables `ZEUS_CLI`, `ZEUS_BIN_DIR`, and `ZEUS_APP_HOME` are also supported. The legacy `--daemon-url` flag is rejected because the daemon does not expose an unauthenticated HTTP endpoint.

### Keyboard Controls

| Key | Action |
| --- | --- |
| `Tab` / `1` `2` `3` | Switch between Downloads, Files, and Cloud views |
| `j` / `k` or `↑` / `↓` | Select row |
| `Space` | Pause, resume, or retry selected download |
| `Ctrl+K` | Open HTTP(S) URL submission bar |
| `Enter` / `Esc` | Submit reviewed URL / cancel proposal |
| `q` / `Ctrl+C` | Quit |

---

## Build & Verify

Requires **Go 1.25.0+**.

```sh
go test ./...
go vet ./...
go build -trimpath -o bin/zeus-tui ./cmd/zeus-tui
```

On Windows, output `bin/zeus-tui.exe`.

- **Unit & contract tests** verify real wire formats, bounded responses, zero silent simulated fallback, terminal-text sanitization, secret-free child environments, review binding, and retry receipts.
- **Opt-in desktop integration (`TestDesktopIntegration`)** runs against the sibling Zeus desktop's `apps/client/tests/acceptance/s14-tui.mjs` harness with a fresh isolated profile and loopback fixtures (verifying shared state, saved PDF hash, file visibility, empty cloud status, and pause/resume integrity).

---

Designed and built by [Verne Ltd.](https://vernesystems.com)
