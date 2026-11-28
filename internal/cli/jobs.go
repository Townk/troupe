package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/Townk/troupe/dialog"
	"github.com/Townk/troupe/internal/resizehook"
	"github.com/Townk/troupe/jobs"
)

// jobsSymbolsDBEnv is the TROUPE_SYMBOLS_DB environment override for
// --symbols-db. Unlike every --theme-* flag it has NO ASK_* fallback: it is
// a new name with no `ask`-era ancestor (spec §4).
const jobsSymbolsDBEnv = "TROUPE_SYMBOLS_DB"

// jobsResizeCmdEnv is TROUPE_RESIZE_CMD (spec §6 Follow): an opaque shell
// command template (%h/%w placeholders) the Follow host mode runs on a
// debounce-confirmed height change, to re-snug its floating pane live. Read
// at startup, --follow only — one-shot keeps the resize wire instead, so
// it's never even looked up there.
const jobsResizeCmdEnv = resizehook.Env

// defaultJobsStateRoot mirrors the job-runner contract's own default
// (chezmoi's home/dot_local/lib/job.zsh): shell `${XDG_STATE_HOME:-~/.local/state}/jobs`
// semantics — an unset OR empty XDG_STATE_HOME falls back, matching `:-`.
func defaultJobsStateRoot() string {
	if v := os.Getenv("XDG_STATE_HOME"); v != "" {
		return filepath.Join(v, "jobs")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "jobs")
}

// defaultSymbolsDB is the built-in --symbols-db default (spec §6).
func defaultSymbolsDB() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "fonts", "nerd-font", "symbols.db")
}

// runJobsWidget is the seam between cli and the interactive jobs widget,
// mirroring runWidget: the default drives the real bubbletea program; tests
// replace it to inject an outcome and capture the options mapping without a
// TTY.
var runJobsWidget = func(o jobs.Options) (jobs.Outcome, error) { return jobs.Run(o) }

func runJobsCmd(args []string) int {
	fs := newFlagSet("jobs")
	theme := registerTheme(fs)

	symbolsDBDefault := defaultSymbolsDB()
	if v, ok := os.LookupEnv(jobsSymbolsDBEnv); ok {
		symbolsDBDefault = v // set-but-empty wins, same convention as the theme flags
	}

	var stateRoot, symbolsDB, selectID string
	var width, launchedHeight int
	var measure, follow, noFrame bool
	var fillHeight int
	fs.StringVar(&stateRoot, "state-root", defaultJobsStateRoot(), "job-runner state directory (one subdir per job)")
	fs.StringVar(&symbolsDB, "symbols-db", symbolsDBDefault, "Nerd Font symbols database for glyph:<name> icon resolution (env "+jobsSymbolsDBEnv+")")
	// Default matches the dialog widgets' own float width (I3 review: at the
	// old 50-col default the >=2-job footer's 45 display cells exceeded
	// InnerWidth(50)=44, so lipgloss auto-stretched the frame past the
	// requested --width). footer() still degrades right-to-left for any
	// narrower --width a caller passes explicitly.
	fs.IntVar(&width, "width", dialog.FloatWidthDefault, "pane width for measurement/sizing")
	fs.BoolVar(&measure, "measure", false, "print the rendered height for the current live-task count and exit (no TUI)")
	fs.IntVar(&launchedHeight, "launched-height", 0, "full-frame height the popup was launched at; on divergence, quit with the resize action (0/absent: never; ignored with --follow)")
	fs.StringVar(&selectID, "select", "", "job id to start the cursor on, if still live (resize relaunch cursor preservation)")
	fs.BoolVar(&follow, "follow", false, "long-lived mode: cancel/logs stream to stdout without quitting (ESC/q exits); ignores --launched-height; honors "+jobsResizeCmdEnv+" (opaque %h/%w resize-hook command, run on a debounced height change)")
	fs.IntVar(&fillHeight, "fill-height", 0, "pad the render with background rows above the footer to exactly this many total rows — pins the hints to the bottom of a fixed-height pane host (0: no padding)")
	fs.BoolVar(&noFrame, "no-frame", false, "render without the dashboard's own rounded border — for pane hosts (e.g. a tmux floating pane) whose own chrome already frames the content; --width becomes the exact total content width (no −2 for borders)")
	_, code, done := parse(fs, args)
	if done {
		return code
	}

	o := jobs.Options{
		Theme:          *theme,
		StateRoot:      stateRoot,
		Resolver:       jobs.NewSQLiteResolver(symbolsDB),
		Width:          width,
		LaunchedHeight: launchedHeight,
		Select:         selectID,
		Follow:         follow,
		Frameless:      noFrame,
		FillHeight:     fillHeight,
	}
	if follow {
		// TROUPE_RESIZE_CMD is read at startup, --follow only (spec §6
		// Follow) — one-shot mode keeps the resize wire instead, so the
		// env var is never even looked up there, let alone wired in.
		o.ResizeCmd = os.Getenv(jobsResizeCmdEnv)
		o.OnAction = printJobsAction
	}

	if measure {
		fmt.Println(jobs.Measure(o))
		return exitOK
	}
	if !hasTTY() {
		return noTTY("jobs")
	}
	out, err := runJobsWidget(o)
	if err != nil {
		return widgetErr("jobs", err)
	}
	// Exit code is always 0 for every jobs outcome (spec §6); at most ONE
	// stdout line here (or none, for dismiss) IS the outcome. The dashboard
	// is persistent (spec §6 rev): there is no "empty" wire action anymore,
	// an empty scan just renders the empty state in place until ESC/q.
	// Follow mode's cancel/logs already printed as they streamed (via
	// OnAction, above) and never reach here as out.Action — only ESC/q's
	// dismiss (the zero value) or a widget error do — so this switch is
	// exactly the one-shot host's contract.
	switch out.Action {
	case "cancel", "logs":
		fmt.Printf("%s\t%s\n", out.Action, out.ID)
	case "resize":
		// Height rides the wire FIRST so the driver can skip its
		// re-measure round trip (spec §6 rev 2026-08-16); the selected id
		// is APPENDED (not required) so the driver can pass it back via
		// --select on the relaunch.
		if out.ID != "" {
			fmt.Printf("resize\t%d\t%s\n", out.Height, out.ID)
		} else {
			fmt.Printf("resize\t%d\n", out.Height)
		}
	}
	return exitOK
}

// printJobsAction is the Follow host mode's OnAction sink (spec §6 Follow):
// each cancel/logs action prints as its own line the instant it fires,
// mirroring the one-shot switch's own "%s\t%s\n" shape below. os.Stdout
// writes go straight to the fd (no bufio.Writer sits in front of it), so
// each Printf call IS the line-buffered, flush-per-line write the spec
// calls for — nothing further to flush.
func printJobsAction(out jobs.Outcome) {
	fmt.Printf("%s\t%s\n", out.Action, out.ID)
}
