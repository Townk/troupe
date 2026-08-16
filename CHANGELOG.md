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

### Fixed

- README library example: `dialog.ConfirmResult` has `Cancelled`/`Value`
  fields, not `Affirmative` — corrected the sample to compile against the
  real API.
