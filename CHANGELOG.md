# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.2.8] - 2026-11-29

### Added

- `--hpad <cols>` on the dialog commands (`confirm`, `line`, `text`,
  `choose`, `form`): the blank columns inside each side of the chrome
  (default 2, unchanged). With `--no-frame --hpad 0` the content meets the
  host pane's edges; `--padding 0` already drops the blank row above the
  title. `HPad` in the dialog option structs (nil keeps the default).
- `--theme-surface <hex>` (and `TROUPE_THEME_SURFACE`): the dialog's
  background — the frame fill and every span painted on it. It was always
  the built-in Mantle (#181825); that stays the default. `Surface` in
  `dialog.Theme`. The `jobs` dashboard keeps Mantle.
- `TROUPE_CANCEL_ON_BLUR`: when set, a dialog that loses focus ends
  unanswered, as if Esc had been pressed (exit 130, or a cancel record on
  the fifo) — even from a text field, where Esc alone first leaves the
  field. It turns the terminal's focus reporting on to hear it. For a host
  that floats dialogs over something clickable (a Rex layer).
- `TROUPE_BLUR_CMD`: a shell command a dialog runs the moment it loses
  focus, before it cancels, so a host can act on the click at once (close
  what the dialog was opened from) instead of after the dialog's teardown.

### Changed

- `form` keeps one height whichever field has focus: a shorter field is
  padded to the tallest one, the height `--measure` prints. A host sized
  from `--measure` no longer gets a `TROUPE_RESIZE_CMD` call when the form
  opens on a short field or when Tab moves between fields, so the pane no
  longer shrinks and grows under the user.

## [0.2.7] - 2026-11-28

### Added

- `--no-frame` on the dialog commands (`confirm`, `line`, `text`,
  `choose`, `form`): draw the dialog without its outer rounded border, for
  a host pane that is already the modal (e.g. a Rex layer). The title,
  rule, fields, hint and background are unchanged; `--width` is then the
  content width plus the horizontal padding, and `--measure` prints two
  rows fewer. With `--no-frame`, a `TROUPE_RESIZE_CMD` re-fit no longer
  holds the previous frame: each state is drawn at once while the host
  resizes (there is no border to show half-drawn). The hook still runs one
  at a time and reports a change made meanwhile, at the newest height,
  when it returns.

## [0.2.6] - 2026-11-28

### Changed

- Dialogs hold the current frame until `TROUPE_RESIZE_CMD` returns. When
  an update would change a dialog's full-frame height (e.g. a form moving
  from a short field to a taller one), troupe keeps drawing the previous
  frame, runs the hook synchronously off the UI goroutine with the new
  `%h`/`%w`, and only shows the new state once the hook returns, fails, or
  3 s pass — so a host that animates the resize (and returns once it has
  settled) never shows the new content clipped inside a still-resizing
  pane. Keys typed during the hold are applied to the dialog, not queued
  or lost; if they move the height again the hook re-fires before the
  frame is released. At startup nothing is drawn until the pane is sized
  and any first re-fit has returned. The dialogs no longer debounce these
  discrete changes; `jobs --follow` keeps its fire-and-forget debounced
  hook. Unset or empty `TROUPE_RESIZE_CMD` behaves exactly as before.

## [0.2.5] - 2026-11-28

### Added

- Dialogs honour `TROUPE_RESIZE_CMD`, the live re-fit hook `troupe jobs
  --follow` already speaks: `troupe form|text|line|choose|confirm` and
  `troupe input --type …` read it once at startup and run it via `sh -c`
  (`%h`/`%w` = the new full-frame height and width) whenever the frame
  height settles on a value other than the one last reported — starting
  from the height `--measure` prints. A form whose first field is shorter
  than its tallest re-fits at startup, and again on every focus change
  between fields of different heights, so the host float no longer
  leaves blank rows under the box. The hook never blocks the UI, its
  failures are ignored, and it never fires after submit/cancel; unset or
  empty means no change at all. The `%h`/`%w` substitution and the
  two-observation debounce are now one shared implementation for jobs
  and the dialogs.

## [0.2.4] - 2026-11-27

### Changed

- Cleared the 18 `golangci-lint` findings that had failed CI's lint job
  since `frame` and `timeline` were folded in (unchecked terminal writes
  and restores are now explicit discards; test fixtures fail the test
  when they cannot be written). No behaviour change.

## [0.2.3] - 2026-11-27

### Fixed

- `troupe frame`: an emoji keeps its variation selector (U+FE0F). The
  grid dropped every zero-width rune, so on a terminal with no
  per-codepoint font override (Rex) emoji such as ♻️ ⚡️ ✈️ ⬆️ showed in
  their monochrome text form inside a picker float. Marked characters
  are drawn last, re-anchored to their own column, so the row stays
  aligned whether the terminal counts them as one cell or two.

## [0.2.1] - 2026-08-17

### Added

- `troupe input`: the `ai-playbook input` compat surface (`--type
  confirm|line|text|choose|form`, `--prompt`, the US/RS form spec, the
  same exit codes) — the chezmoi `input::` shims swap binaries without a
  contract change (troupe consolidation Phase C). The ask-shape verbs
  remain the primary surface; `dialog.MainWithArgs` is the new
  explicit-argv form of `dialog.Main` (which keeps its historical
  read-os.Args contract for ai-playbook's dispatch table).

## [0.2.0] - 2026-08-17

### Added

- `troupe frame` (`frame/`): the titled-box compositor around a child TUI,
  ported verbatim from the chezmoi custom-builds `pty-frame` binary — the
  float chrome the fzf pickers and the tm-scrub lenses run inside. Same
  CLI contract flag for flag (`--title[-file]`, `--hints`, the color
  flags, `--focus-file`, `--focus-remap[-cols/-fg]`, `--bare`, `--tui`,
  `-- CMD…`), same child env (`PTY_FRAME_COLUMNS`/`PTY_FRAME_LINES`),
  same lenient unknown-flag parsing, and the child's exit code relays
  through. Verified byte-identical against the original binary under a
  scripted pty (boxed and `--bare` modes).
- `troupe timeline` (`timeline/`): the scrub-session timeline pane,
  ported verbatim from custom-builds `tm-timeline` — same flags and
  session-file contract (`ladder`/`anchor`/`rung`/`closed`/`focus`,
  `BKP_TM_BIN`). Also verified byte-identical under a scripted pty.
- Env color seeding for both ported widgets, injected by the CLI wrapper
  so the ported parsers stay verbatim: each color flag falls back to
  `TROUPE_FRAME_<FLAG>` / `TROUPE_TIMELINE_<FLAG>` (dashes →
  underscores); explicit flags win (flag > env > default, same
  precedence as the dialog verbs' `--theme-*`). Scoped per widget rather
  than `TROUPE_THEME_*`: these are widget-local colors, not dialog theme
  tokens, and a future dialog `--theme-bg` would collide with frame's
  `--bg` under a shared prefix. No `ASK_*` fallback — the originals
  never read env.
- `troupe frame -h` / `troupe timeline -h` render house help from the
  docs registry (the original binaries had none); the man page and zsh
  completion cover both subcommands via docgen.

### Fixed

- `jobs`: the `--fill-height` flag was missing from the docs registry
  (man page/completion/`troupe jobs -h`) — added.

## [0.1.0] - 2026-08-17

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
- `--theme-gauge`/`TROUPE_THEME_GAUGE` (`ASK_THEME_GAUGE` fallback): the
  color the jobs bar apparatus — fill, baseline caps, and the bar's
  bottom-edge rule — renders in, added to the shared theme flag table
  (docgen man/completion coverage included). Defaults to the theme's
  Catppuccin green.
- `jobs`: the resize wire. tmux popups can't resize after launch, and the
  persistent dashboard's content height changes (tasks appear/finish, the
  empty state) — `--launched-height <n>` (0/absent: never emit resize)
  compares the widget's current full-frame render height against `<n>`
  after each poll and, once that divergence has held for one extra poll
  tick (debounced against mid-transition flapping), quits with the new
  `resize` action so the caller can re-measure and relaunch the popup.
  `--select <id>` starts the cursor on `<id>` if it's still live, and the
  CLI appends it to the resize line (`resize\t<id>`) whenever a job is
  selected when it fires, so a caller round-tripping that id back through
  `--select` on the relaunch keeps the user's selection across the resize.
- `jobs`: host modes (spec §6 rev 2026-08-16). `--follow` is the new
  long-lived host contract for a floating-pane host: `cancel\t<id>` and
  `logs\t<id>` stream to stdout as their own line the instant they fire —
  flushed immediately (no buffering sits in front of stdout) — WITHOUT
  quitting, so the dashboard keeps polling and rendering; only `ESC`/`q`
  exit (0, nothing further on stdout). `--launched-height` and its resize
  wire are ignored in this mode — there's no fixed popup size to compare
  against — and `TROUPE_RESIZE_CMD` (read once at startup, `--follow` only)
  takes over instead: an opaque shell command with `%h`/`%w` placeholders
  (new full-frame height, width), substituted and run via `sh -c` on the
  same one-tick-debounced height change as the resize wire, asynchronously
  and with failures ignored — the mux-agnostic hook a tmux floating pane
  uses to `resize-pane` itself live, zero relaunch. The one-shot (popup)
  host is unaffected: it keeps the resize wire, and never reads the env var.
- `jobs`: `--no-frame` renders the dashboard without its own rounded outer
  border, for pane hosts (e.g. a tmux floating pane) whose own chrome
  already frames the content — the title block, rule, entries, footer, and
  edge-to-edge Mantle background fill are unchanged (`dialog.RenderFrameless`
  is the new export), only the border rows/columns are dropped. `--width`
  under `--no-frame` is the exact total content width (no −2 for a border
  that no longer exists); `--measure` reports the frameless height.
- `jobs`: `--fill-height <n>` (default 0: off) pads the render with blank
  background rows above the footer so the total is exactly `n` rows — the
  fixed-height pane host's footer-pinning knob (the production host spawns
  its float at a fixed 15 rows with live resize suspended, and the hint row
  belongs on the pane's LAST line, not the content bottom). Fill only ever
  pads: a render naturally taller than `n` is left alone, and `n=0` is
  byte-identical to before. Maps to `jobs.Options.FillHeight`.

### Changed

- `jobs`: the resize wire, amended for the popup host's blink (spec §6 rev
  2026-08-16). The action now carries the new height FIRST — `resize\t<h>`,
  or `resize\t<h>\t<id>` with a selection — so the caller skips its own
  re-measure round trip; `Outcome` grew a `Height int` field to carry it.
  And the widget now exits BEFORE painting the divergent layout: the moment
  a poll's rendered height first differs from `--launched-height`, `View()`
  freezes at the frame already on screen and holds it there — through the
  debounce's confirming tick and the final pre-Quit render — so no
  post-divergence frame (not even a since-reverted mid-transition one) ever
  reaches the popup; a revert back to matching before confirmation
  unfreezes and resumes live rendering.

- `jobs`: the live-session layout contract — the gutter is title-aligned (no
  margin of its own: single task is border-inset + 2 spaces + icon directly,
  the same 2 spaces the title's "▓▓▓" sits after; ≥2 tasks add `➜`/blank + 2
  spaces before the icon — the msg row and under-rule indent still follow
  the bar's start column), and every bar in a frame now shares ONE width:
  the percent field is sized by the widest percent text actually rendered
  that frame (e.g. `57.2%` beats `10%`), so every bar's right cap lands in
  the same column — narrower percent text simply right-aligns within that
  shared field, growing its own gap to the cap instead of the bar growing
  to fill it. That shared width is also a shrink-only ratchet for the life
  of the process: once a poll's widest percent text narrows the bar, it
  never grows back on a later poll whose widest text got shorter again (a
  fresh launch resets it). Percent still renders without a decimal when
  integer-valued and with one decimal otherwise (`57%`/`57.2%`), the footer
  still reorders to
  `cancel · logs · dismiss · navigate` (special-meaning hints first,
  `navigate` now the compact `↑↓/jk navigate`) with its width-degrade order
  REVERSED (drop `navigate` first, then `dismiss`; `cancel`/`logs` never
  drop), and one blank row now separates the last entry from the footer
  whenever the down-overflow indicator isn't already the last thing shown.
- `jobs`: the fixed-pane layout revision (spec §6 "fixed-pane layout" rev,
  all user-approved live). The top overflow indicator row is now ALWAYS
  reserved (blank when nothing is hidden above) so entries render one line
  down unconditionally — the up chevron appearing, or the task count
  crossing into overflow, never shifts them; a bottom slot row is likewise
  always present, carrying the centered down chevron directly under the
  last entry's under-rule when entries are hidden below and doubling as
  the blank pre-footer breather otherwise (the chevron no longer spends a
  row of its own). Each entry's text row now leads with the job's 1-based
  FULL-list index ("1. ", stable while scrolling; part of the truncated
  string, so a tight width cuts the message, not the number). Render
  height is now a function of the job count alone — never the cursor —
  pinned by `TestRenderLayoutStability`; worst case is 17 framed / 15
  frameless rows.
- `jobs`: the dashboard title is now "Task runner" (was "Job runner") and
  its empty state reads "No task running" — user-visible copy only, the
  `jobs` subcommand, its flags, and the state-dir contract keep their
  names. The dashboard is also now persistent: it never exits on its own.
  A scan that finds no live job — summoned with none running, or after the
  last one drains — renders the empty state (a single centered muted line
  + a dismiss-only footer) and keeps polling; a job appearing on a later
  poll renders live again. This retires spec §6's ~1s "completed beat" and
  its `empty` wire action — the action wire is now exactly `cancel\t<id>`
  / `logs\t<id>` / nothing (dismiss).
- `jobs`: percent text now right-anchors so its right edge always sits
  exactly 2 columns from the dialog border, softening 8fc7a86's exactly-2
  cap-gap rule — the bar's cap column stays shared and shrink-only
  ratcheted as before, but the gap between the cap and the percent text now
  varies (with the text's own width, and with how far the ratchet has
  clamped the bar) instead of being fixed, so the text itself never drifts
  off the border regardless of how narrow the shared bar has shrunk.

### Fixed

- README library example: `dialog.ConfirmResult` has `Cancelled`/`Value`
  fields, not `Affirmative` — corrected the sample to compile against the
  real API.
- `jobs`: the overflow window now shows 3 entries (not 2), matching the
  spec's overflow mock — `jobsInset` is jobs' own chrome cost (not
  `dialog/frame.go`'s), so freeing it lets `maxVisible` grow to 3 while
  the worst case (both overflow indicators) still lands at exactly the
  17-row ceiling. The post-last-job "completed beat" now uses a genuine
  one-shot relative delay (`tea.Tick`) instead of `tea.Every`, which
  aligns to the wall clock and could fire the `empty` action after as
  little as ~0ms instead of the intended ~1s. The `>=2`-job footer no
  longer forces the frame past the requested `--width` (it used to at the
  old 50-col default: 45 display cells against `InnerWidth(50)`=44) — the
  default width is now `dialog.FloatWidthDefault` (57), and the footer
  itself degrades right-to-left (dropping `logs`, then `cancel`; `dismiss`
  never drops) whenever it still wouldn't fit a narrower `--width`.
- The top-level usage banner and man page's NAME line listed the widgets as
  `(confirm/line/text/choose/form)`, omitting `jobs`; the cross-cutting flag
  line also claimed every subcommand accepts `--title/--padding/--inset`,
  which `jobs` doesn't. Both now match `troupe jobs -h`/the man page's FLAGS
  section: the tagline lists `jobs`, and the cross-cutting line calls out
  the `jobs` exception.
- `jobs`: each entry's row 3 was rendering as a full-width divider — the
  Muted color, spanning the entire content width and bleeding out under the
  percent field — instead of the bar's own bottom frame edge. It's now
  exactly the bar's columns (same width and left offset as row 2's bar
  segment), painted in the gauge hue rather than Muted. The bar's fill,
  baseline, both caps, and this bottom edge now all share one gauge style
  (`--theme-gauge`), instead of the previous fill/baseline+caps color split.
- `jobs`: a task's right cap (`🭾`) could go missing the instant it left
  indeterminate/0% — `renderBar` decided the 0%-left-cap-only case by the
  ROUNDED filled-cell count (`filled<=0`) rather than by `pct` itself, so a
  genuinely nonzero percent (e.g. a just-started task's `0.4%`) that still
  rounded down to 0 filled cells on a narrow-enough shared/ratcheted bar
  silently fell into the 0% branch and rendered with no right cap at all.
  It now switches on `pct<=0`, so any `pct>0` always gets its right cap,
  even at zero fill.
- `jobs`: `formatPercent` could render a decimal at 100% (e.g. `100.0%`) for
  fractional input that rounds up to 100 — wider than any other percent
  text the shared bar's ratchet was sized against. Any `pct>=100` now
  clamps to a plain `100%`, no decimal, so `99.9%` (5 cells) is the widest
  possible percent text and a task crossing into 100 never widens the
  shared bars or trips a false ratchet shrink.
- `jobs`: `renderBar`'s right cap could go missing again, this time at the
  OTHER boundary — a task short of done (e.g. `99.9%`, or any `pct` at or
  above `100-50/barW`) could round UP to `filled==barW` on a narrow-enough
  shared/ratcheted bar, and the `filled>=barW` branch folded that into the
  100%-solid-fill case, rendering it visually indistinguishable from done
  with no right cap at all — the exact bug class the earlier 0%-side fix
  (above) closed, just mirrored: at `barW=1`, round-half-up already
  collapses any `pct>=50` into "looks finished." The branch now switches on
  `pct>=100` instead, and the default (partial) branch reserves one cell
  for the right cap by clamping `filled` to at most `barW-1` — no `pct<100`
  bar can ever render as solid fill. A render-level regression matrix
  (`TestRenderRightCapSurvivesOverflowAndClamp`) pins the fix across
  overflow window position (first/middle/last visible), natural vs.
  ratchet-clamped shared width, and both frame modes.
- `jobs --follow` (the pane-host, long-lived mode): the bubbletea inline
  (non-altscreen) renderer let any transient frame taller than the host
  pane scroll the pane's own pty, and tmux's floating-pane redraw then
  smeared the scrolled-out content back into view on the next repaint —
  live-observed as garbage lines accumulating after repeated
  scroll/dismiss/reopen cycles. Follow now renders into the alternate
  screen buffer (`tea.View.AltScreen`); one-shot (the popup host) is
  unchanged — it stays inline, same as every other troupe dialog widget.
  Verified on a scratch tmux socket: the pre-fix inline build pushed over
  120k lines into an 8-row pane's scrollback history within ~2.5s of
  --follow polling (the pty-scroll signature); the altscreen build added
  zero. Additionally, Follow's displayed frame is now clamped to at most
  the model's last-known pane height (`m.hookHeight`, the same baseline
  `TROUPE_RESIZE_CMD`'s debounce already tracks) — the render used for the
  resize-hook's own height-change detection stays unclamped, only the
  frame actually painted is capped — so no follow-mode frame can exceed
  the pane's last-known size even in the one tick between a content change
  landing and the resize hook catching up.
- `jobs`: `renderBar`'s no-fill contract, settled for good after the cap
  bug's third live recurrence: a bar with NO visible fill (indeterminate,
  0%, or a real pct whose rounded fill is 0 cells) now renders the FULL
  frame — left cap, baseline, right cap (`🭽▔…▔🭾`) — instead of the
  left-cap-only shape the two earlier boundary fixes still produced; a
  partial fill keeps only the right cap (the fill consumes the left one),
  100% stays solid with neither, and the degenerate `barW<=2` widths
  collapse the frame caps-first (left cap winning the last cell). The
  goldens and contract tables were rewritten against the user-approved
  mock — the previous "fixes" kept failing live precisely because the
  goldens had been regenerated from the buggy output, certifying the bug
  as truth (a warning to that effect now sits on the golden block).
