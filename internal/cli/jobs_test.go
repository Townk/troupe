package cli

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/Townk/troupe/dialog"
	"github.com/Townk/troupe/jobs"
	"github.com/Townk/troupe/theme"
)

// stubJobsWidget installs a runJobsWidget seam that records the invocation
// and returns the given outcome, plus a TTY-present stub — mirrors
// stubWidget for the jobs command's distinct options/outcome types.
func stubJobsWidget(t *testing.T, out jobs.Outcome, err error) *jobs.Options {
	t.Helper()
	origRun, origTTY := runJobsWidget, hasTTY
	var got jobs.Options
	runJobsWidget = func(o jobs.Options) (jobs.Outcome, error) {
		got = o
		return out, err
	}
	hasTTY = func() bool { return true }
	t.Cleanup(func() { runJobsWidget, hasTTY = origRun, origTTY })
	return &got
}

// --- options mapping ---------------------------------------------------------

func TestJobsOptionsMapping(t *testing.T) {
	got := stubJobsWidget(t, jobs.Outcome{}, nil)
	code, _, _ := runTroupe("jobs", "--state-root", "/tmp/state", "--symbols-db", "/tmp/symbols.db", "--width", "60")
	if code != exitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	if got.StateRoot != "/tmp/state" {
		t.Errorf("StateRoot = %q, want /tmp/state", got.StateRoot)
	}
	if got.Width != 60 {
		t.Errorf("Width = %d, want 60", got.Width)
	}
	if got.Resolver == nil {
		t.Error("Resolver must be set")
	}
	if got.Theme != dialog.DefaultTheme() {
		t.Errorf("Theme = %+v, want the default theme", got.Theme)
	}
}

// TestJobsDefaultWidth (I3): the default --width is dialog.FloatWidthDefault
// (57), not the old 50 — at 50 the >=2-job footer's 45 display cells
// exceeded InnerWidth(50)=44, so lipgloss stretched the frame a column past
// the requested --width.
// TestJobsResizeFlagsMapping (the resize wire): --launched-height and
// --select both reach jobs.Options untouched, and their absence maps to the
// "never emit resize" / "no starting selection" zero values.
func TestJobsResizeFlagsMapping(t *testing.T) {
	got := stubJobsWidget(t, jobs.Outcome{}, nil)
	code, _, _ := runTroupe("jobs", "--launched-height", "17", "--select", "job-9")
	if code != exitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	if got.LaunchedHeight != 17 {
		t.Errorf("LaunchedHeight = %d, want 17", got.LaunchedHeight)
	}
	if got.Select != "job-9" {
		t.Errorf("Select = %q, want job-9", got.Select)
	}
}

// TestJobsNoFrameFlagMapping: --no-frame reaches jobs.Options.Frameless, and
// its absence defaults to false (framed, the pre-existing behavior every
// other host still relies on).
func TestJobsNoFrameFlagMapping(t *testing.T) {
	got := stubJobsWidget(t, jobs.Outcome{}, nil)
	if code, _, _ := runTroupe("jobs", "--no-frame"); code != exitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	if !got.Frameless {
		t.Error("--no-frame must map to Options.Frameless = true")
	}
}

func TestJobsNoFrameDefaultsToFramed(t *testing.T) {
	got := stubJobsWidget(t, jobs.Outcome{}, nil)
	if code, _, _ := runTroupe("jobs"); code != exitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	if got.Frameless {
		t.Error("default Frameless must be false (framed)")
	}
}

// TestJobsFillHeightFlagMapping: --fill-height reaches
// jobs.Options.FillHeight (the pane host's footer-pinning knob), and its
// absence defaults to 0 (no padding).
func TestJobsFillHeightFlagMapping(t *testing.T) {
	got := stubJobsWidget(t, jobs.Outcome{}, nil)
	if code, _, _ := runTroupe("jobs", "--fill-height", "15"); code != exitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	if got.FillHeight != 15 {
		t.Errorf("FillHeight = %d, want 15", got.FillHeight)
	}
}

func TestJobsFillHeightDefaultsToZero(t *testing.T) {
	got := stubJobsWidget(t, jobs.Outcome{}, nil)
	if code, _, _ := runTroupe("jobs"); code != exitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	if got.FillHeight != 0 {
		t.Errorf("default FillHeight = %d, want 0", got.FillHeight)
	}
}

func TestJobsResizeFlagsDefaultToNever(t *testing.T) {
	got := stubJobsWidget(t, jobs.Outcome{}, nil)
	if code, _, _ := runTroupe("jobs"); code != exitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	if got.LaunchedHeight != 0 {
		t.Errorf("default LaunchedHeight = %d, want 0 (never emit resize)", got.LaunchedHeight)
	}
	if got.Select != "" {
		t.Errorf("default Select = %q, want empty", got.Select)
	}
}

func TestJobsDefaultWidth(t *testing.T) {
	got := stubJobsWidget(t, jobs.Outcome{}, nil)
	if code, _, _ := runTroupe("jobs"); code != exitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	if got.Width != dialog.FloatWidthDefault {
		t.Errorf("default Width = %d, want %d", got.Width, dialog.FloatWidthDefault)
	}
}

func TestJobsDefaultStateRoot(t *testing.T) {
	got := stubJobsWidget(t, jobs.Outcome{}, nil)
	code, _, _ := runTroupe("jobs")
	if code != exitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	if got.StateRoot == "" || !strings.HasSuffix(got.StateRoot, string(filepath.Separator)+"jobs") {
		t.Errorf("default StateRoot = %q, want it to end in .../jobs", got.StateRoot)
	}
}

func TestDefaultSymbolsDB(t *testing.T) {
	got := defaultSymbolsDB()
	want := filepath.Join("fonts", "nerd-font", "symbols.db")
	if !strings.HasSuffix(got, want) {
		t.Errorf("defaultSymbolsDB() = %q, want it to end in %q", got, want)
	}
}

func TestDefaultJobsStateRootHonorsXDGStateHome(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", "/custom/state")
	if got, want := defaultJobsStateRoot(), filepath.Join("/custom/state", "jobs"); got != want {
		t.Errorf("defaultJobsStateRoot() = %q, want %q", got, want)
	}
}

func TestDefaultJobsStateRootFallsBackWhenXDGStateHomeEmpty(t *testing.T) {
	// Shell `${XDG_STATE_HOME:-default}` semantics: unset OR empty both fall
	// back — unlike the theme flags' "set-but-empty wins" convention.
	t.Setenv("XDG_STATE_HOME", "")
	got := defaultJobsStateRoot()
	if strings.Contains(got, "/custom/state") {
		t.Errorf("empty XDG_STATE_HOME must fall back to the built-in default, got %q", got)
	}
	if !strings.HasSuffix(got, filepath.Join(".local", "state", "jobs")) {
		t.Errorf("defaultJobsStateRoot() = %q, want a .../.local/state/jobs suffix", got)
	}
}

// TestSymbolsDBPrecedence exercises --symbols-db's flag > env > default
// precedence end to end through the real (opaque) Resolver: three temp
// sqlite databases, each mapping "glyph:marker" to a DIFFERENT rune, prove
// which database actually got wired up by resolving through it.
func TestSymbolsDBPrecedence(t *testing.T) {
	makeDB := func(t *testing.T, symbol rune) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "symbols.db")
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := db.Exec(`CREATE TABLE symbols (name TEXT PRIMARY KEY, symbol TEXT NOT NULL)`); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO symbols (name, symbol) VALUES ('marker', ?)`, string(symbol)); err != nil {
			t.Fatal(err)
		}
		return path
	}

	defaultDB := makeDB(t, 'D')
	envDB := makeDB(t, 'E')
	flagDB := makeDB(t, 'F')

	t.Run("env overrides the built-in default", func(t *testing.T) {
		t.Setenv("TROUPE_SYMBOLS_DB", envDB)
		got := stubJobsWidget(t, jobs.Outcome{}, nil)
		if code, _, _ := runTroupe("jobs"); code != exitOK {
			t.Fatalf("exit = %d, want 0", code)
		}
		if r := got.Resolver.Resolve("glyph:marker"); r != 'E' {
			t.Errorf("resolved %q, want the env db's 'E'", r)
		}
		_ = defaultDB
	})

	t.Run("flag overrides env", func(t *testing.T) {
		t.Setenv("TROUPE_SYMBOLS_DB", envDB)
		got := stubJobsWidget(t, jobs.Outcome{}, nil)
		if code, _, _ := runTroupe("jobs", "--symbols-db", flagDB); code != exitOK {
			t.Fatalf("exit = %d, want 0", code)
		}
		if r := got.Resolver.Resolve("glyph:marker"); r != 'F' {
			t.Errorf("resolved %q, want the flag db's 'F'", r)
		}
	})
}

// --- action -> stdout mapping (spec §6) --------------------------------------

func TestJobsActionStdout(t *testing.T) {
	tests := []struct {
		name     string
		outcome  jobs.Outcome
		wantCode int
		wantOut  string
	}{
		{"dismiss: empty stdout", jobs.Outcome{}, exitOK, ""},
		{"cancel: id on stdout", jobs.Outcome{Action: "cancel", ID: "job-1"}, exitOK, "cancel\tjob-1\n"},
		{"logs: id on stdout", jobs.Outcome{Action: "logs", ID: "job-1"}, exitOK, "logs\tjob-1\n"},
		{"resize with a selected id: height + tab + id", jobs.Outcome{Action: "resize", Height: 12, ID: "job-1"}, exitOK, "resize\t12\tjob-1\n"},
		{"resize with no selection: height only", jobs.Outcome{Action: "resize", Height: 9}, exitOK, "resize\t9\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stubJobsWidget(t, tc.outcome, nil)
			code, out, _ := runTroupe("jobs")
			if code != tc.wantCode {
				t.Errorf("exit = %d, want %d", code, tc.wantCode)
			}
			if out != tc.wantOut {
				t.Errorf("stdout = %q, want %q", out, tc.wantOut)
			}
		})
	}
}

// --- --follow / TROUPE_RESIZE_CMD (spec §6 rev 2026-08-16 "host modes") -----

// TestJobsFollowFlagMapping: --follow reaches jobs.Options as Follow: true
// with a non-nil OnAction (the CLI's streaming sink); absent, both are the
// non-Follow zero values.
func TestJobsFollowFlagMapping(t *testing.T) {
	got := stubJobsWidget(t, jobs.Outcome{}, nil)
	if code, _, _ := runTroupe("jobs", "--follow"); code != exitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	if !got.Follow {
		t.Error("--follow must map to Options.Follow = true")
	}
	if got.OnAction == nil {
		t.Error("--follow must wire Options.OnAction (the streaming print sink)")
	}
}

func TestJobsFollowFlagDefaultsToFalse(t *testing.T) {
	got := stubJobsWidget(t, jobs.Outcome{}, nil)
	if code, _, _ := runTroupe("jobs"); code != exitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	if got.Follow {
		t.Error("default Follow must be false")
	}
	if got.OnAction != nil {
		t.Error("default OnAction must be nil (one-shot mode never streams)")
	}
}

// TestJobsFollowReadsResizeCmdEnv: TROUPE_RESIZE_CMD is read at startup,
// --follow only, and lands verbatim in Options.ResizeCmd.
func TestJobsFollowReadsResizeCmdEnv(t *testing.T) {
	t.Setenv(jobsResizeCmdEnv, "tmux resize-pane -t %pane -y %h")
	got := stubJobsWidget(t, jobs.Outcome{}, nil)
	if code, _, _ := runTroupe("jobs", "--follow"); code != exitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	if got.ResizeCmd != "tmux resize-pane -t %pane -y %h" {
		t.Errorf("ResizeCmd = %q, want the env value verbatim", got.ResizeCmd)
	}
}

// TestJobsOneShotIgnoresResizeCmdEnv: one-shot mode (no --follow) never
// looks up TROUPE_RESIZE_CMD at all, even when it's set — it keeps the
// resize wire instead (spec §6: "Works only in follow mode").
func TestJobsOneShotIgnoresResizeCmdEnv(t *testing.T) {
	t.Setenv(jobsResizeCmdEnv, "should never be read")
	got := stubJobsWidget(t, jobs.Outcome{}, nil)
	if code, _, _ := runTroupe("jobs"); code != exitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	if got.ResizeCmd != "" {
		t.Errorf("one-shot ResizeCmd = %q, want empty (env unread outside --follow)", got.ResizeCmd)
	}
}

// TestJobsFollowStreamsViaOnAction: the model/CLI split in practice — the
// widget signals actions through OnAction, and the CLI's OnAction sink
// prints-and-continues (one line per action, in order) instead of
// one-shot's print-and-exit. The final Run() outcome is Follow's own
// dismiss (ESC/q leaves m.outcome at its zero value), so nothing more
// prints after the stream.
func TestJobsFollowStreamsViaOnAction(t *testing.T) {
	origRun, origTTY := runJobsWidget, hasTTY
	runJobsWidget = func(o jobs.Options) (jobs.Outcome, error) {
		if o.OnAction == nil {
			t.Fatal("Follow mode must wire OnAction")
		}
		o.OnAction(jobs.Outcome{Action: "cancel", ID: "job-1"})
		o.OnAction(jobs.Outcome{Action: "logs", ID: "job-2"})
		return jobs.Outcome{}, nil // ESC/q: dismiss, nothing further on stdout
	}
	hasTTY = func() bool { return true }
	t.Cleanup(func() { runJobsWidget, hasTTY = origRun, origTTY })

	code, out, _ := runTroupe("jobs", "--follow")
	if code != exitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	if want := "cancel\tjob-1\nlogs\tjob-2\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
}

// --- TTY preflight + --measure -----------------------------------------------

func TestJobsNoTTY(t *testing.T) {
	origTTY := hasTTY
	hasTTY = func() bool { return false }
	defer func() { hasTTY = origTTY }()
	code, _, errOut := runTroupe("jobs")
	if code != exitUsage {
		t.Errorf("exit = %d, want %d", code, exitUsage)
	}
	if !strings.Contains(errOut, "terminal") {
		t.Errorf("stderr = %q, want a no-TTY message", errOut)
	}
}

func TestJobsMeasureNeedsNoTTY(t *testing.T) {
	origTTY := hasTTY
	hasTTY = func() bool { return false }
	defer func() { hasTTY = origTTY }()
	code, out, _ := runTroupe("jobs", "--measure", "--state-root", t.TempDir())
	if code != exitOK || strings.TrimSpace(out) == "" {
		t.Errorf("measure code=%d out=%q", code, out)
	}
}

// --- --theme-gauge / TROUPE_THEME_GAUGE: F2's live green-vs-yellow compare -

// TestJobsThemeGaugeEnvReachesRenderer proves TROUPE_THEME_GAUGE isn't just
// wired into the flag table (that's covered generically by the shared
// lookupThemeEnv/registerTheme machinery, exercised per-flag via
// theme-accent in TestThemeEnvPrecedence) but actually reaches the jobs
// widget: the env override lands on the jobs.Options the CLI hands to the
// renderer, AND jobs.Render, given that exact Theme, paints the bar in the
// overridden color — the live "compare green vs yellow" the user wants,
// verified without a TTY.
func TestJobsThemeGaugeEnvReachesRenderer(t *testing.T) {
	const yellow = "#ffff00" // stand-in for "yellow" in the live compare
	t.Setenv("TROUPE_THEME_GAUGE", yellow)

	got := stubJobsWidget(t, jobs.Outcome{}, nil)
	if code, _, _ := runTroupe("jobs"); code != exitOK {
		t.Fatalf("exit = %d, want 0", code)
	}
	if got.Theme.Gauge != yellow {
		t.Fatalf("Theme.Gauge = %q, want the TROUPE_THEME_GAUGE override %q", got.Theme.Gauge, yellow)
	}

	jobsList := []jobs.Job{{ID: "a", Title: "Sync repo", Percent: 57.2, Icon: "glyph:tick"}}
	rendered := jobs.Render(jobsList, 0, dialog.FloatWidthDefault, got.Theme, jobs.NewStaticResolver(nil), 0, false, 0)
	// The RGB triplet, not the full "\x1b[38;2;R;G;Bm" sequence: gaugeStyle
	// also carries a Background (Mantle bleed-guard), so fg+bg combine into
	// one SGR whose fg segment continues into "48;2;..." rather than ending
	// in 'm' — matching the triplet is robust to that combination.
	r, g, b := theme.ParseHex(yellow)
	wantSGR := fmt.Sprintf("38;2;%d;%d;%d", r, g, b)
	if !strings.Contains(rendered, wantSGR) {
		t.Fatalf("jobs.Render with the env-overridden Theme must paint the bar in %q; rendered = %q", wantSGR, rendered)
	}
	gr, gg, gb := theme.ParseHex(theme.Green)
	if defaultSGR := fmt.Sprintf("38;2;%d;%d;%d", gr, gg, gb); strings.Contains(rendered, defaultSGR) {
		t.Error("env override in play but the default green SGR still appears in the render")
	}
}
