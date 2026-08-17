# troupe

[![CI](https://github.com/Townk/troupe/actions/workflows/ci.yml/badge.svg)](https://github.com/Townk/troupe/actions/workflows/ci.yml)
[![codecov](https://codecov.io/gh/Townk/troupe/branch/master/graph/badge.svg)](https://codecov.io/gh/Townk/troupe)
[![Go Reference](https://pkg.go.dev/badge/github.com/Townk/troupe.svg)](https://pkg.go.dev/github.com/Townk/troupe)
[![Latest release](https://img.shields.io/github/v/release/Townk/troupe)](https://github.com/Townk/troupe/releases)
[![License](https://img.shields.io/github/license/Townk/troupe)](LICENSE)

A collection of themed TUI widgets for any terminal application: usable as
**pure Go libraries** by Go programs, and as **subcommands of one `troupe`
binary** by shell scripts. Widgets take the terminal stage on cue, play one
scene (a dialog, a dashboard, a timeline, a framed child), hand back a
result, and exit.

Not in scope: application logic. The house pattern holds everywhere —
*logic stays in the caller (shell or app); troupe renders and reflects.*

## Install

### Go toolchain / prebuilt binaries

Install the latest binary with the Go toolchain:

```sh
go install github.com/Townk/troupe/cmd/troupe@latest
```

Or download a prebuilt binary for your platform (linux / macOS ×
amd64 / arm64) from the [Releases](https://github.com/Townk/troupe/releases)
page and place it on your `PATH`.

Check your version:

```sh
troupe --version
```

### Shell completion & man pages

Zsh completion and man pages are bundled in release archives. Install them
from the checked-in artifacts:

- **Completion:** Copy `completions/_troupe` onto a directory in your `fpath`
  (e.g., `~/.local/share/zsh/site-functions`).
- **Man page:** Copy `docs/man/troupe.1` into a `man1` directory on your
  `MANPATH` (e.g., `~/.local/share/man/man1`).

## Widgets

| Widget | Package | CLI verb(s) | Status |
|---|---|---|---|
| Dialogs (confirm/line/text/choose/form) | `troupe/dialog` | `troupe confirm\|line\|text\|choose\|form` | v0.1 |
| Task dashboard | `troupe/jobs` | `troupe jobs` | v0.1 |
| Framed child (titled-box compositor) | `troupe/frame` | `troupe frame -- CMD…` | v0.2 |
| Scrub timeline pane | `troupe/timeline` | `troupe timeline <session-dir>` | v0.2 |

Exit codes are consistent across the dialog widgets and jobs: `0`
submit/affirmative · `1` confirm-negative · `130` cancel · `2` usage.
`troupe frame` relays the CHILD's exit code (its whole job is to get out
of the way); `troupe timeline` exits `0` on quit/close, `1` on an empty
ladder, `2` on usage.

## Library usage

Every widget package is importable directly — no subprocess, no binary
required:

```go
package main

import (
	"fmt"
	"os"

	"github.com/Townk/troupe/dialog"
)

func main() {
	result, err := dialog.RunConfirm(dialog.ConfirmOptions{
		Title:  "Deploy",
		Prompt: "Push to production?",
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if result.Cancelled || result.Value != "yes" {
		os.Exit(1)
	}
}
```

## Theming

Every widget accepts `--theme-*` flags with environment fallbacks
(precedence: flag > env > default, set-but-empty wins). The environment
prefix is `TROUPE_*`; every lookup falls back to the matching `ASK_*` name
so existing ai-playbook/`ask` exports keep working during migration.

## Documentation

- [`docs/specifications/troupe-design.md`](docs/specifications/troupe-design.md)
  — the binding design spec.
- [`docs/architecture/adrs/`](docs/architecture/adrs/) — architecture
  decision records, starting with
  [ADR-0001](docs/architecture/adrs/0001-troupe-charter.md), which records
  why troupe exists as its own repository.

## License

Apache-2.0 — see [LICENSE](LICENSE).
