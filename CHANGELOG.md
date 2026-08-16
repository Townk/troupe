# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Extracted the dialog and theme widgets from ai-playbook: `dialog/`
  (confirm/line/text/choose/form + frame chrome, KeyHint, measure machinery)
  and `theme/` (palette, hex helpers), imports rewritten to
  `github.com/Townk/troupe`. The `troupe` binary (`internal/cli`,
  `cmd/troupe`) exposes the same widget verbs and flags as ai-playbook's
  `ask`, renamed on the user-visible surface (usage text, `troupe.1` man
  page, `_troupe` zsh completion, version line). `cmd/docgen` regenerates
  both, trimmed to troupe's own registry.
- Env contract (spec §4): every `--theme-*` flag resolves `TROUPE_<FLAG>`
  first, falling back to `ASK_<FLAG>` — existing ai-playbook/`ask` exports
  keep working during migration. Precedence is flag > env > default,
  set-but-empty wins at each step.
- `jobs/`: the job-runner dashboard widget (spec §6) and its `troupe jobs`
  CLI surface — a ~4Hz read-only poll of the job-runner state directory
  (`--state-root`, default `${XDG_STATE_HOME:-~/.local/state}/jobs`,
  mirroring the chezmoi job-runner contract) rendered as a themed, centered,
  scrollable list (≤17 rows, shrink-to-fit) inside the shared dialog frame
  chrome. Each job is a 3-row entry — message, cursor/icon/bar/percent, an
  under-rule — with a capsule progress bar (`█` fill over `▔` baseline,
  `🭽`/`🭾` caps) and `glyph:<name>` icons resolved against a Nerd Font
  symbols database (`--symbols-db`, CGO-free via `modernc.org/sqlite`,
  per-run cached, gear fallback). `↑↓`/`jk` move the cursor (shown only with
  ≥2 jobs); `ESC`/`q` dismiss; `Ctrl+C` emits `cancel\t<id>`; `Enter` emits
  `logs\t<id>`; the last job finishing shows a ~1s completed beat before
  emitting `empty` — all as ONE stdout line, exit 0 always (the caller owns
  cancel/logs/re-launch). `--measure` prints the rendered height for the
  current live-job count. `dialog.RenderFrame`/`dialog.InnerWidth` are new
  small exports so jobs reuses the exact frame chrome and background-bleed
  discipline instead of duplicating it.

### Fixed

- README library example: `dialog.ConfirmResult` has `Cancelled`/`Value`
  fields, not `Affirmative` — corrected the sample to compile against the
  real API.
