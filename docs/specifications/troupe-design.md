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

**Layout (17 framed / 15 frameless rows worst case; fixed row slots):**
frame chrome (▓▓▓ `Task runner` title + rule), then the ALWAYS-reserved top
overflow slot (a full row: centered `􏁷` when entries are hidden above,
blank otherwise — entries never shift when the chevron appears), then per
job a 3-row entry —

```
      1. Tick 2 of 5                  ← "N. " full-list index + msg
  ➜  󰀡  ████████▔▔▔▔▔▔▔▔▔▔🭾  57.2%   ← cursor · icon · bar · percent
      ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔          ← under-rule
```

— msg falls back to the title, truncated with the `N. ` index (the job's
1-based position in the FULL list, stable while scrolling) kept as part of
the string. Bar: `█` fill over `▔` baseline with `🭽`/`🭾` caps; a bar with
NO visible fill (indeterminate, 0%, or a pct whose rounded fill is 0 cells)
renders the FULL frame — both caps — while any partial fill keeps only the
right cap (the fill consumes the left one) and 100% is solid fill with
neither; below 100% one cell is always reserved for the right cap, so a
nearly-done bar never looks finished. Percent is integer-valued with no
decimal (`57%`, and `100%` never carries one) or fractional with one
(`57.2%`); all bars in a frame share ONE width (sized by the widest percent
text rendered, shrink-only ratcheted across polls) so every right cap lands
in the same column, and each percent text right-anchors its right edge 2
columns from the dialog border, the lead-in gap flexing instead. The gutter
is dynamic: a single job reserves no cursor column at all (border-inset, 2
spaces, icon); ≥2 jobs show 2 spaces, `➜`/blank, 2 spaces, icon — the msg
row and under-rule indent follow the bar's start column either way. Cursor
`➜` and the navigate hint appear only with ≥2 jobs. After the entries, the
ALWAYS-present bottom slot row: the centered `􏁸` down chevron when entries
are hidden below (sitting directly under the last entry's under-rule),
blank otherwise (doubling as the pre-footer breather); centered scroll
window (choose's `windowBounds` logic). Both slots being unconditional
makes the render height a function of the job count alone — never the
cursor (the pane host depends on this; see the fill/resize note below).
`--fill-height <n>` (0/absent: off) pads blank background rows above the
footer so the total render is exactly `n` rows — the fixed-height pane
host's footer-pinning knob (hints on the pane's LAST line, not the content
bottom). Footer via KeyHint, special-meaning hints first: `󰘴 C cancel · 󰌑
logs · 󱊷 dismiss` (+ `↑↓/jk navigate` when ≥2), narrowing right to left —
`navigate` first, then `dismiss` — whenever the line would overflow the
requested width; `cancel` and `logs` never drop. No elapsed time; no log
tail.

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
  mode simply renders within whatever size it has. NOTE (as-built): the
  production tmux host currently does NOT export the hook — live float
  resizing is suspended after `resize-pane` storms on a floating pane were
  observed corrupting the parent window's manual size (window pinned
  smaller/larger than the client; needs a controlled repro, upstream
  tmux#5135 report candidate). The pane spawns at a fixed 15 rows and the
  widget fills it via `--fill-height 15` instead.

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

*Rev (fixed-pane layout, 2026-08-16 live session): the bar's no-fill state
is now the FULL frame (both caps — the missing-right-cap fix's approved
contract); the old "exactly 2 columns from the percent text" cap-gap rule
is superseded by the shared bar width + percent right-anchor pair above;
entries carry a `N. ` full-list index; the top and bottom overflow slots
are unconditional rows (no more entry shift / height flap); the new
`--fill-height` flag pins the footer to a fixed-height host pane; and the
worst case is 17 framed / 15 frameless rows ("≤17 shrink-to-fit" holds only
with fill-height off).*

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
