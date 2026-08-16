# troupe — a troupe of terminal widgets

**Date:** 2026-08-15
**Status:** Draft for review
**Repo (new):** `github.com/Townk/troupe` — Go library + one `troupe` binary
**Seeds:** ai-playbook's dialog subtree; custom-builds `pty-frame` + `tm-timeline`; the new jobs dashboard

## 1. Charter

A collection of themed TUI widgets for any terminal application: usable as
**pure Go libraries** by Go programs, and as **subcommands of one `troupe`
binary** by shell scripts. Widgets take the terminal stage on cue, play one
scene (a dialog, a dashboard, a timeline, a framed child), hand back a
result, and exit.

Not in scope: application logic. The house pattern holds everywhere —
*logic stays in the caller (shell or app); troupe renders and reflects.*

## 2. Supersedes ADR-0009's "not a separate repo" clause

ai-playbook's ADR-0009 retired the standalone `ai-assist-input` binary into
that module and declared the `ask` binary ships from there, "NOT a separate
repo". That reasoning held while ai-playbook was the only consumer. It no
longer is: the widget set now serves at least three applications
(ai-playbook, Terminal Time Machine's scrub UI, the job runner) and two
languages of caller (Go, zsh). troupe's ADR-0001 records this supersession
with that reason; ai-playbook gains a dependency on troupe and keeps
`ai-playbook input` as a thin private wrapper (its float plumbing —
`--out-fifo`/`--in-fifo`/`--history`/`--thinking` — stays private to
ai-playbook, per its own ask spec).

`ai-assist-input` and `ai-assist-pager` are ai-playbook's ancestors and are
NOT folded — nothing is taken from them.

## 3. Module layout (library-first)

```
github.com/Townk/troupe
  theme/       palette, ParseHex/Darken/Bg-FgANSI, frame constants,
               scrollbar/gauge primitives (promoted from ai-playbook's
               internal/ui where they live private today)
  dialog/      confirm/line/text/choose/form widgets + frame chrome +
               KeyHint + measure machinery   (from ai-playbook pkg/dialog)
  jobs/        the job-runner dashboard widget (NEW — §6)
  frame/       titled-box compositor hosting a child TUI in a sub-pty
               (from custom-builds/pty-frame)
  timeline/    the tm scrub timeline pane (from custom-builds/tm-timeline)
  internal/cli the troupe CLI layer (from internal/askcli + new verbs)
  cmd/troupe/  thin main
  cmd/docgen/  man + zsh completion generator (deterministic, diff-gated)
```

Deviation from ai-playbook's `pkg/` convention, deliberately: troupe is a
library first, so widget packages sit at module root and import paths read
`troupe/dialog`, `troupe/theme` — the charm style. The binary surface:

```
troupe confirm|line|text|choose|form   (ask's verbs, unchanged semantics)
troupe jobs                            (§6)
troupe frame -- CMD…                   (pty-frame's CLI, renamed)
troupe timeline <session-dir>          (tm-timeline's CLI, renamed)
```

Exit codes keep ask's contract: 0 submit/affirmative · 1 confirm-negative ·
130 cancel · 2 usage.

## 4. Theming and env compatibility

`--theme-*` flags with env fallbacks, precedence flag > env > default,
set-but-empty wins (ask's documented behavior). Env prefix becomes
`TROUPE_*`; every lookup falls back to the matching `ASK_*` name so existing
exports (`theme::args`, `theme-common.zsh`) keep working until chezmoi
migrates. The background-bleed discipline and `KeyHint` conventions are
copied wholesale from `pkg/dialog` — not re-derived.

## 5. Migration and compatibility (staged)

- **v0.1 (unblocks the job runner):** dialogs + theme extracted verbatim
  (imports rewritten; the five `climeta` escaping helpers inlined),
  `troupe jobs` implemented, docgen/Makefile/goreleaser/CI mirrored from
  ai-playbook (Apache-2.0, stdlib tests, golangci via `tool` directive,
  `make check` gate, keepachangelog, gpg-signed conventional commits, no
  AI trailers). An `ask` compatibility: chezmoi's Gofile pins
  `troupe`; the `ask` pin stays until every shim migrates, then drops.
- **v0.2:** `frame` + `timeline` fold-in; chezmoi's custom-builds/pty-frame
  and tm-timeline retire; their zsh callers (zj pickers, backup-tm) rewire
  to `troupe frame`/`troupe timeline`. Separate chezmoi phase with its own
  Mode B (tm scrub is validated territory).
- **ai-playbook:** swaps `pkg/dialog` for the troupe dependency, deletes
  the four extracted directories, keeps `ai-playbook input` as wrapper.
  Its own release cadence; not a blocker for v0.1.
- **Not folded:** pinentry-ui (Rust — a someday rewrite candidate), the
  zsh scaffolding (`mux_dialog`, `spin::`, input-common — they become
  callers), `ai-assist-*` ancestors.

## 6. The jobs dashboard widget (`troupe jobs`)

The terminal twin of the Hammerspoon capsule stack, per the approved mocks.

**Data:** read-only poll (~4 Hz) of the job-runner state dir
(`--state-root`, default `${XDG_STATE_HOME:-~/.local/state}/jobs`): every
dir with `meta.json` and no `result` is a live job; sidecar `progress` line
`<epoch> <pct> <msg…>` (pct may be fractional; negative = indeterminate).
The schema is owned by the chezmoi silo map; troupe documents it as a
consumer.

**Icons:** `meta.icon` `glyph:<nf-name>` resolved to a rune via the
symbols database (`--symbols-db`, default
`~/.local/share/fonts/nerd-font/symbols.db`; env `TROUPE_SYMBOLS_DB`),
CGO-free sqlite (modernc.org/sqlite), cached per run; unresolvable or
absent → a generic gear glyph. `swatch:`/SVG specs render the gear (GUI-only
forms).

**Layout (≤17 rows total, shrink-to-fit):** frame chrome (▓▓▓ `Task runner`
title + rule) then per job a 3-row entry —

```
      Tick 2 of 5                     ← msg (fallback: title), truncated
  ➜  󰀡  ████████▔▔▔▔▔▔▔▔▔▔🭾  57.2%   ← cursor · icon · bar · percent
      ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔          ← under-rule
```

— bar `█` fill over `▔` baseline with `🭽`/`🭾` caps as mocked (0% keeps the
left cap); percent is integer-valued with no decimal (`57%`) or fractional
with one (`57.2%`), and the bar's right cap always sits exactly 2 columns
from the percent text — the bar flexes width to absorb any gap a shorter
percent string would otherwise leave, rather than padding the text. The
gutter is dynamic: a single job reserves no cursor column at all
(border-inset, 2 spaces, icon); ≥2 jobs show 2 spaces, `➜`/blank, 2 spaces,
icon — the msg row and under-rule indent follow the bar's start column
either way. Cursor `➜` and the navigate hint appear only with ≥2 jobs.
Overflow: centered `􏁷`/`􏁸` rows when jobs exceed the window; centered scroll
window (choose's `windowBounds` logic). One blank row separates the last
entry (or its bottom overflow indicator) from the footer, except when the
down-indicator is already the last thing shown. Footer via KeyHint,
special-meaning hints first: `󰘴 C cancel · 󰌑 logs · 󱊷 dismiss` (+
`↑↓/jk navigate` when ≥2), narrowing right to left — `navigate` first, then
`dismiss` — whenever the line would overflow the requested width; `cancel`
and `logs` never drop. No elapsed time; no log tail.

**Interaction (renderer emits, caller orchestrates):**

| Key | Behavior |
|---|---|
| `↑`/`↓` (`j`/`k`) | move cursor |
| `ESC` / `q` | exit 0, empty stdout (dismissed) |
| `Ctrl+C` | exit 0, stdout `cancel\t<id>` (the selected job) |
| `Enter` | exit 0, stdout `logs\t<id>` |

The dashboard is persistent: it does not exit on its own except for the
resize wire below. A scan that finds no live job — summoned with none
running, or after the last one drains — renders a single centered muted
`No task running` line and a dismiss-only footer, and keeps polling; a job
appearing on a later poll renders live again. The action wire is exactly
`cancel\t<id>` / `logs\t<id>` / `resize[\t<id>]` / nothing (dismiss) — the
~1s completed beat and its `empty` action are retired.

**Resize:** tmux popups cannot resize after launch, and this dashboard's
content height changes (jobs appear/finish, the empty state). `--launched-
height <n>` tells the widget the full-frame height its popup was actually
sized to at launch (0/absent, the default — every inline caller included —
means "never emit resize"). After each poll, the widget compares its
CURRENT full-frame render height against `<n>`; once that comparison has
differed for one full extra poll tick in a row (debounced — a single
divergent tick is treated as a mid-transition frame, not a real content
change), the widget quits with the resize action so the caller can
re-measure and relaunch it: `resize` alone, or `resize\t<id>` when a job is
selected at the moment it fires. `--select <id>` is the matching
cursor-preservation half — at startup, if `<id>` is still a live job, the
cursor starts there instead of at the top — so a caller round-tripping the
resize line's `<id>` back through `--select` on the relaunch keeps the
user's selection across the resize.

`--measure` prints the rendered height for the current job count (float
sizing), like its dialog siblings.

The caller (the chezmoi driver, spec'd in the job-runner document §6 rev 3)
owns the confirm dialog, the actual cancel, the log tab, and every
re-launch — including the resize relaunch above.

**Revision (2026-08-16): host modes.** Two hosting contracts:

- **One-shot (popup host, the default):** as above — at most one action
  line, then exit. Blink-shortening amendments to the resize wire: on a
  debounce-confirmed height change the model exits BEFORE painting the new
  layout (freeze the last good frame — no shrunken-content flash inside
  the old popup), and the action now carries the new height so the host
  skips its re-measure round trip: `resize\t<h>[\t<selected-id>]`.
- **Follow (`--follow`, floating-pane host):** long-lived. Actions stream
  as line-buffered stdout lines (`cancel\t<id>`, `logs\t<id>`) WITHOUT
  exiting — the host consumes them while the dashboard keeps rendering (a
  cancelled task disappears via the normal poll; a log tab opens
  elsewhere; the dialog genuinely stays open). ESC/q exit the process
  (the hosting pane closes with it). Height changes never hit the wire in
  this mode: when the host exports `TROUPE_RESIZE_CMD` (an opaque command
  template; `%h` → new total height, `%w` → width), the model runs it on
  change — the mux-agnostic hook that lets a tmux floating pane (`tmux
  new-pane` floats, 3.7b+) re-snug live via `resize-pane`, zero relaunch,
  cursor untouched. Hook failures are ignored; without the hook, follow
  mode simply renders within whatever size it has.

*Rev (this change): the dashboard's auto-close (completed beat + `empty`
wire action) is retired in favor of the persistent empty state above; the
title is now "Task runner" (user-visible copy only — the `jobs` subcommand,
its flags, and the state-dir contract keep their names).*

*Rev (live-session layout contract): the gutter is now dynamic (no reserved
cursor column with a single job); the bar always keeps exactly a 2-column
gap before the percent text by flexing its own width instead of padding the
text; percent drops its decimal when integer-valued; the footer reorders to
cancel/logs/dismiss/navigate with a REVERSED width-degrade order (navigate
drops first, then dismiss; cancel/logs never drop) and a compact
`↑↓/jk navigate` hint; and a blank row now separates the last entry from the
footer except when the down-overflow indicator is already the last row
shown.*

*Rev (resize wire): tmux popups can't resize themselves after launch, so
the dashboard now asks its host to. New `--launched-height <n>` (0/absent:
never emit resize) and `--select <id>` (start the cursor on `<id>` if
still live) flags; the action wire gains `resize[\t<id>]`, debounced one
poll tick past the first divergence to avoid mid-transition flapping. The
caller owns the actual relaunch, same as every other action.*

## 7. Testing

stdlib-only, table-driven, rendered-string assertions (the house style);
pure layout functions (bar, entry, window math) unit-tested exhaustively
against the mock strings; a fake state-dir fixture drives poll/refresh
tests; `hasTTY`/runner seams as function variables. `make check` green is
the gate for every commit.
