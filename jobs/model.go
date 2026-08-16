// model.go is the bubbletea model driving `troupe jobs`: a 250ms poll of the
// state directory, cursor movement, and the four terminal actions (spec §6).
// The widget renders and reflects only — it never cancels a job, tails logs,
// or re-launches anything; the caller (the chezmoi job-runner driver) does
// that in response to the ONE action line this widget prints to stdout.
package jobs

import (
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/Townk/troupe/dialog"
)

// pollEvery is the state-dir poll cadence (spec §6: "~4 Hz"). A var so tests
// can shrink it.
var pollEvery = 250 * time.Millisecond

// completedBeat is how long the dashboard stays open, showing the completed
// (empty) state, after the last live job disappears, before quitting with
// the "empty" action (spec §6: "brief completed state (~1s)"). A var so
// tests don't have to sleep a full second.
var completedBeat = 1 * time.Second

// Options configures one `troupe jobs` run.
type Options struct {
	Theme     dialog.Theme
	StateRoot string
	Resolver  IconResolver
	Width     int
}

// Outcome is what the widget hands back to the caller: at most one action.
// The zero value (Action == "") is the dismiss outcome (ESC/q): empty stdout.
type Outcome struct {
	Action string // "" (dismiss) | "cancel" | "logs" | "empty"
	ID     string // the selected job's id ("cancel"/"logs" only)
}

// pollTickMsg fires every pollEvery to re-scan the state directory.
type pollTickMsg struct{}

// completedBeatMsg fires completedBeat after the live job count first drops
// to zero.
type completedBeatMsg struct{}

func pollCmd() tea.Cmd {
	return tea.Every(pollEvery, func(time.Time) tea.Msg { return pollTickMsg{} })
}

// completedBeatCmd uses tea.Tick, NOT tea.Every: tea.Every aligns to the
// wall clock (fine for pollCmd's steady repeating cadence), so a one-shot
// deadline scheduled with it fires at the next wall-clock boundary that's a
// multiple of completedBeat — anywhere from ~0 to completedBeat after this
// call, not "completedBeat from now". tea.Tick re-schedules relative to
// "now", giving the genuine ~1s beat the spec calls for instead of an
// occasional near-instant flicker (see dialog/wave.go:208-211 for the same
// distinction documented against waveTick's repeating case).
func completedBeatCmd() tea.Cmd {
	return tea.Tick(completedBeat, func(time.Time) tea.Msg { return completedBeatMsg{} })
}

// model is the bubbletea model. Unexported: Run/Measure are the only public
// entry points (mirroring dialog's own model), same-package tests drive
// Update directly (mirroring dialog's field.handle tests) so the action wire
// is exercised without a live TTY.
type model struct {
	opts Options

	jobsList []Job
	cursor   int

	// completing is set the first poll that finds zero live jobs; the
	// completedBeat timer is already running once true, and a job
	// reappearing before it fires cancels back to the normal listing.
	completing bool

	outcome  Outcome
	quitting bool
}

func newModel(o Options) model {
	m := model{opts: o}
	// Seed the first render with real data instead of an empty frame for
	// the first pollEvery tick.
	if jobsList, err := Scan(o.StateRoot); err == nil {
		m.jobsList = jobsList
	}
	if len(m.jobsList) == 0 {
		m.completing = true
	}
	return m
}

func (m model) Init() tea.Cmd {
	if m.completing {
		return tea.Batch(pollCmd(), completedBeatCmd())
	}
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
		return m, nil

	case pollTickMsg:
		jobsList, err := Scan(m.opts.StateRoot)
		if err == nil {
			m.jobsList = jobsList
		}
		if len(m.jobsList) == 0 {
			if !m.completing {
				m.completing = true
				return m, tea.Batch(pollCmd(), completedBeatCmd())
			}
			return m, pollCmd()
		}
		m.completing = false
		if m.cursor >= len(m.jobsList) {
			m.cursor = len(m.jobsList) - 1
		}
		if m.cursor < 0 {
			m.cursor = 0
		}
		return m, pollCmd()

	case completedBeatMsg:
		if m.completing {
			m.outcome = Outcome{Action: "empty"}
			m.quitting = true
			return m, tea.Quit
		}
		return m, nil

	case tea.KeyPressMsg:
		switch {
		case msg.Code == tea.KeyEscape || msg.Code == 'q':
			m.quitting = true
			return m, tea.Quit
		case msg.String() == "ctrl+c":
			if id := m.selectedID(); id != "" {
				m.outcome = Outcome{Action: "cancel", ID: id}
			}
			m.quitting = true
			return m, tea.Quit
		case msg.Code == tea.KeyEnter:
			if id := m.selectedID(); id != "" {
				m.outcome = Outcome{Action: "logs", ID: id}
			}
			m.quitting = true
			return m, tea.Quit
		case msg.Code == 'j' || msg.Code == tea.KeyDown:
			if m.cursor < len(m.jobsList)-1 {
				m.cursor++
			}
			return m, nil
		case msg.Code == 'k' || msg.Code == tea.KeyUp:
			if m.cursor > 0 {
				m.cursor--
			}
			return m, nil
		}
		return m, nil
	}
	return m, nil
}

func (m model) render() string {
	return Render(m.jobsList, m.cursor, m.opts.Width, m.opts.Theme, m.opts.Resolver)
}

func (m model) View() tea.View {
	v := tea.NewView(m.render())
	v.KeyboardEnhancements = tea.KeyboardEnhancements{ReportAllKeysAsEscapeCodes: true}
	return v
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
	m := newModel(o)
	return strings.Count(m.render(), "\n") + 1
}
