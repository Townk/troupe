package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/Townk/troupe/dialog"
	"github.com/Townk/troupe/jobs"
)

// jobsSymbolsDBEnv is the TROUPE_SYMBOLS_DB environment override for
// --symbols-db. Unlike every --theme-* flag it has NO ASK_* fallback: it is
// a new name with no `ask`-era ancestor (spec §4).
const jobsSymbolsDBEnv = "TROUPE_SYMBOLS_DB"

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
	var measure bool
	fs.StringVar(&stateRoot, "state-root", defaultJobsStateRoot(), "job-runner state directory (one subdir per job)")
	fs.StringVar(&symbolsDB, "symbols-db", symbolsDBDefault, "Nerd Font symbols database for glyph:<name> icon resolution (env "+jobsSymbolsDBEnv+")")
	// Default matches the dialog widgets' own float width (I3 review: at the
	// old 50-col default the >=2-job footer's 45 display cells exceeded
	// InnerWidth(50)=44, so lipgloss auto-stretched the frame past the
	// requested --width). footer() still degrades right-to-left for any
	// narrower --width a caller passes explicitly.
	fs.IntVar(&width, "width", dialog.FloatWidthDefault, "pane width for measurement/sizing")
	fs.BoolVar(&measure, "measure", false, "print the rendered height for the current live-task count and exit (no TUI)")
	fs.IntVar(&launchedHeight, "launched-height", 0, "full-frame height the popup was launched at; on divergence, quit with the resize action (0/absent: never)")
	fs.StringVar(&selectID, "select", "", "job id to start the cursor on, if still live (resize relaunch cursor preservation)")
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
	// Exit code is always 0 for every jobs outcome (spec §6); the ONE stdout
	// line — or none, for dismiss — IS the outcome. The dashboard is
	// persistent (spec §6 rev): there is no "empty" wire action anymore, an
	// empty scan just renders the empty state in place until ESC/q.
	switch out.Action {
	case "cancel", "logs":
		fmt.Printf("%s\t%s\n", out.Action, out.ID)
	case "resize":
		// The resize line stays bare when no job is selected; the ID is
		// APPENDED (not required) so the driver can pass it back via
		// --select on the relaunch (spec §6, resize wire).
		if out.ID != "" {
			fmt.Printf("resize\t%s\n", out.ID)
		} else {
			fmt.Println("resize")
		}
	}
	return exitOK
}
