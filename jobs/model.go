// model.go is the bubbletea model driving `troupe jobs`: a 250ms poll of the
// state directory, cursor movement, and the terminal actions (spec §6 rev:
// dismiss/cancel/logs/resize — the dashboard is persistent, so there is no
// auto-close action anymore; an empty scan just renders the empty state and
// keeps polling). The widget renders and reflects only — it never cancels a
// job, tails logs, or re-launches anything; the caller does that in
// response to the actions this widget hands out. Two host modes (spec §6
// rev 2026-08-16 "host modes"): one-shot (the default, popup host) prints
// at most ONE action line to stdout and exits — resize is its one exception
// to "reflects only": tmux popups cannot resize after launch, so when the
// rendered frame height drifts from the height the caller launched the
// popup at (--launched-height), the widget exits BEFORE painting the new
// layout (frozen last-good frame) and asks its host to re-measure and
// relaunch it, height riding the wire (`resize\t<h>[\t<id>]`). Follow (the
// floating-pane host) is long-lived: cancel/logs stream through
// Options.OnAction without quitting, --launched-height is ignored, and
// Options.ResizeCmd (the CLI's TROUPE_RESIZE_CMD) drives a live re-snug
// hook on the same debounced height-change instead.
package jobs

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/Townk/troupe/dialog"
)

// pollEvery is the state-dir poll cadence (spec §6: "~4 Hz"). A var so tests
// can shrink it.
var pollEvery = 250 * time.Millisecond

// Options configures one `troupe jobs` run.
type Options struct {
	Theme     dialog.Theme
	StateRoot string
	Resolver  IconResolver
	Width     int

	// LaunchedHeight is the full-frame render height (lines) the caller's
	// popup was actually sized to at launch. 0 (the zero value, and every
	// inline/non-popup caller) means "never emit resize" — tmux popups are
	// the only launch shape that can't resize itself after the fact, so
	// only a caller that passes this opts into the divergence check at all.
	LaunchedHeight int

	// Select is a job id to start the cursor on, when it is still live at
	// startup — the resize wire's cursor-preservation half: the caller
	// re-launches this same widget after a relaunch and hands back the id
	// the resize outcome carried, so the new instance's cursor lands back
	// where the user left it instead of resetting to the top.
	Select string

	// Follow switches to the long-lived host mode (spec §6 rev 2026-08-16
	// "host modes", Follow): cancel/logs stream through OnAction instead of
	// quitting, ESC/q is the only way out, --launched-height's resize wire
	// never fires (a floating pane has no fixed launch size to compare
	// against), and ResizeCmd drives re-snug instead.
	Follow bool

	// OnAction is called synchronously, in Follow mode only, each time a
	// cancel/logs action fires — instead of quitting, so the caller (the
	// CLI layer) can print the line and let the dashboard keep running. The
	// model only signals; OnAction is where the caller actually prints
	// (mirrors the Run/CLI split: the widget renders and reflects, the
	// caller owns process-level effects). Nil is a safe no-op; a real
	// Follow run always wires one.
	OnAction func(Outcome)

	// Frameless renders the dashboard without its own rounded outer border
	// (jobs.Render's frameless param) — for pane hosts (e.g. a tmux floating
	// pane) whose own chrome already frames the content, so troupe's border
	// would double up with the host's. Title block, rule, entries, footer,
	// and the edge-to-edge Mantle background fill are unchanged; only the
	// border rows/columns are dropped, and --width becomes the exact total
	// content width (no −2 for borders).
	Frameless bool

	// FillHeight, when >0, pads the render with background rows above the
	// footer so the total height is exactly this many rows — the fixed-height
	// pane host pins the hints to the dialog bottom (live resize suspended).
	FillHeight int

	// ResizeCmd is the TROUPE_RESIZE_CMD hook template (spec §6 Follow): an
	// opaque shell command with %h/%w placeholders, substituted with the
	// new full-frame height and Width and run via `sh -c` on a debounce-
	// confirmed height change. Empty (the default, and always in non-Follow
	// runs — one-shot keeps the resize wire instead): no hook. The CLI
	// layer reads TROUPE_RESIZE_CMD at startup; Follow gates its use here
	// too, so passing it without Follow is inert.
	ResizeCmd string
}

// Outcome is what the widget hands back to the caller: at most one action.
// The zero value (Action == "") is the dismiss outcome (ESC/q): empty stdout.
type Outcome struct {
	Action string // "" (dismiss) | "cancel" | "logs" | "resize"
	Height int    // "resize" only: the new full-frame height (spec §6 rev: `resize\t<h>[\t<id>]` — the caller skips its re-measure round trip)
	ID     string // the selected job's id ("cancel"/"logs" always; "resize" only when a job is selected)
}

// pollTickMsg fires every pollEvery to re-scan the state directory.
type pollTickMsg struct{}

func pollCmd() tea.Cmd {
	return tea.Every(pollEvery, func(time.Time) tea.Msg { return pollTickMsg{} })
}

// model is the bubbletea model. Unexported: Run/Measure are the only public
// entry points (mirroring dialog's own model), same-package tests drive
// Update directly (mirroring dialog's field.handle tests) so the action wire
// is exercised without a live TTY.
type model struct {
	opts Options

	jobsList []Job
	cursor   int

	outcome  Outcome
	quitting bool

	// heightDivergent is the resize debounce: set once the rendered height
	// first differs from its baseline (opts.LaunchedHeight in one-shot
	// mode, hookHeight in Follow mode — the two never coexist in one run,
	// so one field serves both), cleared the moment a poll finds them equal
	// again. Only a SECOND consecutive divergent poll fires (the resize
	// outcome in one-shot; the ResizeCmd hook in Follow) — a lone divergent
	// tick is treated as a mid-transition frame (e.g. a job's row count
	// about to settle back), not a real content-height change.
	heightDivergent bool

	// frozen/frozenView implement the resize wire's exit-before-repaint
	// contract (spec §6 rev 2026-08-16, one-shot only): the instant a poll's
	// height FIRST diverges from opts.LaunchedHeight, View() freezes at
	// frozenView — the frame that was already on screen going into that
	// tick — and holds it there through the confirming tick and the final
	// pre-Quit render, so no post-divergence frame (not even a
	// since-reverted mid-transition one) ever reaches the screen. Cleared
	// the moment a tick's height matches the baseline again.
	frozen     bool
	frozenView string

	// hookHeight is Follow mode's ResizeCmd debounce baseline (spec §6
	// Follow): unlike LaunchedHeight (fixed — the caller relaunches after
	// resize), Follow never relaunches, so this must move to the new height
	// every time the hook fires, or every later poll would refire against a
	// stale baseline. Seeded at construction to the initial render height.
	hookHeight int

	// barWidthRatchet is the shared bar width every entry in this frame
	// renders with, once ratcheted (the user's bar-width contract point 3):
	// 0 means "unset — no render has happened yet"; otherwise it's the
	// minimum natural bar width (Render.NaturalBarWidth) ever observed this
	// process run. It only ever shrinks — a later poll whose widest percent
	// text got shorter (so bars could grow back) still renders at this
	// narrower width — and resets only on a fresh process (a resize wire
	// relaunch starts a new model, and so a fresh ratchet: contract's
	// explicit "keep it simple" call).
	barWidthRatchet int
}

// applyBarWidthRatchet recomputes this state's natural (unratcheted) bar
// width and folds it into the shrink-only ratchet: the ratchet only ever
// moves down to a new, smaller natural width, never back up. Called from
// every Update path that can change what's visible (poll, cursor move,
// resize) and once at construction, so by the time render()/View() runs,
// m.barWidthRatchet already reflects the current jobsList/cursor/width —
// render() itself has a value receiver and cannot persist state, so this
// mutation must happen here, in Update, not there (contract point 4: render
// stays pure, the model owns the ratchet).
func (m *model) applyBarWidthRatchet() {
	natural := NaturalBarWidth(m.jobsList, m.cursor, m.opts.Width, m.opts.Frameless)
	if natural <= 0 {
		return
	}
	if m.barWidthRatchet == 0 || natural < m.barWidthRatchet {
		m.barWidthRatchet = natural
	}
}

func newModel(o Options) model {
	m := model{opts: o}
	// Seed the first render with real data instead of an empty frame for
	// the first pollEvery tick.
	if jobsList, err := Scan(o.StateRoot); err == nil {
		m.jobsList = jobsList
	}
	// Cursor preservation across a resize relaunch: start on the job the
	// caller says was selected before, if it's still live.
	if o.Select != "" {
		for i, j := range m.jobsList {
			if j.ID == o.Select {
				m.cursor = i
				break
			}
		}
	}
	m.applyBarWidthRatchet()
	m.hookHeight = m.height() // Follow's ResizeCmd baseline; harmless when unused
	return m
}

// height returns the current full-frame render height (lines), the same
// measure Measure uses for --measure.
func (m model) height() int {
	return strings.Count(m.render(), "\n") + 1
}

func (m model) Init() tea.Cmd {
	return pollCmd()
}

// selectedID returns the id of the job under the cursor, or "" when there is
// none (empty list).
func (m model) selectedID() string {
	if m.cursor < 0 || m.cursor >= len(m.jobsList) {
		return ""
	}
	return m.jobsList[m.cursor].ID
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.opts.Width = msg.Width
		m.applyBarWidthRatchet()
		return m, nil

	case pollTickMsg:
		// Captured BEFORE any mutation below: exactly what's on screen right
		// now (m.render() against the model's still-unmutated fields). This
		// poll's candidate frozen frame, if it turns out to be the first
		// tick where the height diverges (one-shot resize wire, below).
		preScanView := m.render()

		jobsList, err := Scan(m.opts.StateRoot)
		if err == nil {
			m.jobsList = jobsList
		}
		if m.cursor >= len(m.jobsList) {
			m.cursor = len(m.jobsList) - 1
		}
		if m.cursor < 0 {
			m.cursor = 0
		}
		m.applyBarWidthRatchet()

		// The resize wire (0/absent LaunchedHeight, or Follow mode: never
		// emit resize — every inline caller, and every Follow run): compare
		// THIS poll's full-frame height against the height the caller's
		// popup was launched at, debounced across one extra tick so a
		// mid-transition frame can't flap the popup. Exit-before-repaint
		// (spec §6 rev 2026-08-16): the moment the height first diverges,
		// freeze View() at preScanView (the frame already on screen) and
		// hold it — through the confirming tick and the final pre-Quit
		// render — so the new layout never paints before exit; a revert to
		// matching before confirmation unfreezes and resumes live
		// rendering.
		if !m.opts.Follow && m.opts.LaunchedHeight > 0 {
			if m.height() != m.opts.LaunchedHeight {
				if m.heightDivergent {
					m.outcome = Outcome{Action: "resize", Height: m.height(), ID: m.selectedID()}
					m.quitting = true
					return m, tea.Quit
				}
				m.heightDivergent = true
				m.frozen = true
				m.frozenView = preScanView
			} else {
				m.heightDivergent = false
				m.frozen = false
				m.frozenView = ""
			}
		}

		// Follow mode's ResizeCmd hook (spec §6 Follow): same two-tick
		// debounce, but against the self-updating hookHeight baseline
		// instead of a fixed LaunchedHeight — Follow never relaunches, so
		// the baseline must move to the new height once the hook fires, or
		// every later poll would refire against a stale one. No freeze
		// here: Follow keeps rendering live — the HOST pane resizes, not
		// the content.
		var hookCmd tea.Cmd
		if m.opts.Follow && m.opts.ResizeCmd != "" {
			if current := m.height(); current != m.hookHeight {
				if m.heightDivergent {
					hookCmd = runResizeHook(m.opts.ResizeCmd, current, m.opts.Width)
					m.hookHeight = current
					m.heightDivergent = false
				} else {
					m.heightDivergent = true
				}
			} else {
				m.heightDivergent = false
			}
		}

		return m, tea.Batch(pollCmd(), hookCmd)

	case tea.KeyPressMsg:
		switch {
		case msg.Code == tea.KeyEscape || msg.Code == 'q':
			m.quitting = true
			return m, tea.Quit
		case msg.String() == "ctrl+c":
			id := m.selectedID()
			if m.opts.Follow {
				if id != "" && m.opts.OnAction != nil {
					m.opts.OnAction(Outcome{Action: "cancel", ID: id})
				}
				return m, nil // Follow: streams, never quits (spec §6 Follow)
			}
			if id != "" {
				m.outcome = Outcome{Action: "cancel", ID: id}
			}
			m.quitting = true
			return m, tea.Quit
		case msg.Code == tea.KeyEnter:
			id := m.selectedID()
			if m.opts.Follow {
				if id != "" && m.opts.OnAction != nil {
					m.opts.OnAction(Outcome{Action: "logs", ID: id})
				}
				return m, nil // Follow: streams, never quits (spec §6 Follow)
			}
			if id != "" {
				m.outcome = Outcome{Action: "logs", ID: id}
			}
			m.quitting = true
			return m, tea.Quit
		case msg.Code == 'j' || msg.Code == tea.KeyDown:
			if m.cursor < len(m.jobsList)-1 {
				m.cursor++
			}
			m.applyBarWidthRatchet()
			return m, nil
		case msg.Code == 'k' || msg.Code == tea.KeyUp:
			if m.cursor > 0 {
				m.cursor--
			}
			m.applyBarWidthRatchet()
			return m, nil
		}
		return m, nil
	}
	return m, nil
}

func (m model) render() string {
	return Render(m.jobsList, m.cursor, m.opts.Width, m.opts.Theme, m.opts.Resolver, m.barWidthRatchet, m.opts.Frameless, m.opts.FillHeight)
}

func (m model) View() tea.View {
	content := m.render()
	if m.frozen {
		// Exit-before-repaint (spec §6 rev 2026-08-16): a confirmed-pending
		// or just-confirmed height divergence freezes the screen at the
		// last good pre-divergence frame instead of the current (already
		// diverged) content.
		content = m.frozenView
	}
	if m.opts.Follow {
		// Transient-clamp (defect 2, pane-host pty-scroll fix): Follow never
		// freezes like one-shot does — it keeps rendering live and lets the
		// HOST pane resize via ResizeCmd instead — but that leaves a gap
		// between a content change (e.g. a job list growing) and the resize
		// hook actually landing. In that gap the bubbletea inline renderer
		// would happily emit a frame taller than the pane, which scrolls
		// the pane's own pty and leaves garbage smeared behind on tmux's
		// floating-pane redraw. m.hookHeight is the model's own record of
		// what it last told (or, before any hook fires, was constructed
		// against) the pane's height to be — the one height value it
		// actually knows, as opposed to the terminal's real current size,
		// which the model never observes directly. Clamping the DISPLAYED
		// content to at most that many rows (never m.render()'s own
		// unclamped return, which the height()/hook-debounce bookkeeping
		// above still needs unclamped to detect the growth in the first
		// place) guarantees no follow-mode frame ever exceeds the last
		// known pane height, even for the one tick between the change
		// landing and the hook's resize catching up.
		content = clampToKnownHeight(content, m.hookHeight)
	}
	v := tea.NewView(content)
	v.AltScreen = m.opts.Follow
	v.KeyboardEnhancements = tea.KeyboardEnhancements{ReportAllKeysAsEscapeCodes: true}
	return v
}

// clampToKnownHeight truncates content to at most maxRows lines, dropping
// any excess from the bottom — Follow mode's transient-overflow guard
// (defect 2): never emit more rows than the smaller of (content, the last
// known pane height). maxRows<=0 (no known height yet — shouldn't happen
// once a model is constructed, since hookHeight is seeded at construction)
// is treated as "no clamp", returning content unchanged rather than
// producing an empty frame.
func clampToKnownHeight(content string, maxRows int) string {
	if maxRows <= 0 {
		return content
	}
	lines := strings.Split(content, "\n")
	if len(lines) <= maxRows {
		return content
	}
	return strings.Join(lines[:maxRows], "\n")
}

// runResizeHook is the seam Update calls to build the ResizeCmd hook
// command: a var so tests can substitute a recording stub (mirroring the
// house's hasTTY/runWidget seam convention) and assert invocation
// count/args directly, without spawning a real shell or unpacking the
// tea.Batch the real Cmd rides in.
var runResizeHook = runResizeHookCmd

// resizeHookRanMsg is the (unhandled — Update's switch falls through to
// `return m, nil` for it) tea.Msg runResizeHookCmd produces once the hook
// process exits. It exists only so the Cmd func returns SOME Msg; nothing
// observes its value.
type resizeHookRanMsg struct{}

// runResizeHookCmd substitutes %h (height) and %w (width) into template and
// runs the result via `sh -c` (spec §6 Follow: TROUPE_RESIZE_CMD). Like
// every tea.Cmd, the bubbletea runtime executes it in its own goroutine, so
// this never blocks Update/View; failures are ignored by contract.
func runResizeHookCmd(template string, height, width int) tea.Cmd {
	return func() tea.Msg {
		cmdStr := strings.ReplaceAll(template, "%h", strconv.Itoa(height))
		cmdStr = strings.ReplaceAll(cmdStr, "%w", strconv.Itoa(width))
		_ = exec.Command("sh", "-c", cmdStr).Run() // fire-and-forget; errors ignored
		return resizeHookRanMsg{}
	}
}

// Run drives the dashboard as an interactive tea.Program and returns the
// terminal outcome. It never touches stdout or exits the process — that
// contract (one action line, exit 0 always) belongs to the CLI layer
// (internal/cli/jobs.go), mirroring how dialog.RunConfirm et al. separate
// the widget from the process-level contract.
func Run(o Options) (Outcome, error) {
	fm, err := tea.NewProgram(
		newModel(o),
		tea.WithOutput(os.Stderr),
		tea.WithColorProfile(colorprofile.TrueColor),
	).Run()
	if err != nil {
		return Outcome{}, err
	}
	return fm.(model).outcome, nil
}

// Measure returns the rendered height (lines) of the dashboard for the
// state root's CURRENT live-job count, at o.Width — no TUI, no poll loop
// (`troupe jobs --measure`, spec §6). ANSI escapes contain no newlines, so
// no stripping is required — mirrors dialog's measureHeight.
func Measure(o Options) int {
	return newModel(o).height()
}
