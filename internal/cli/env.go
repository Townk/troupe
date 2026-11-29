package cli

import (
	"flag"
	"os"
	"strings"

	"github.com/Townk/troupe/dialog"
	"github.com/Townk/troupe/internal/resizehook"
)

// envName maps a theme flag name to its primary TROUPE_* environment
// variable name: "theme-accent" → "TROUPE_THEME_ACCENT".
func envName(flag string) string {
	return "TROUPE_" + strings.ToUpper(strings.ReplaceAll(flag, "-", "_"))
}

// legacyEnvName maps a theme flag name to its ASK_* fallback environment
// variable name (ai-playbook/`ask`'s original prefix): "theme-accent" →
// "ASK_THEME_ACCENT". troupe's env contract (spec §4) resolves TROUPE_<X>
// first, then falls back to ASK_<X>, so existing `ask`-era exports
// (theme::args, theme-common.zsh) keep working during migration.
func legacyEnvName(flag string) string {
	return "ASK_" + strings.ToUpper(strings.ReplaceAll(flag, "-", "_"))
}

// lookupThemeEnv resolves a theme flag's environment override, trying
// TROUPE_<FLAG> first and ASK_<FLAG> second. Per-flag "set-but-empty wins":
// os.LookupEnv reports presence separately from value, so an exported-but-
// empty TROUPE_<FLAG> wins over ASK_<FLAG> (even a non-empty one), exactly as
// an exported-but-empty ASK_<FLAG> wins over the built-in default. Only an
// UNSET TROUPE_<FLAG> falls through to check ASK_<FLAG>.
func lookupThemeEnv(flag string) (string, bool) {
	if v, ok := os.LookupEnv(envName(flag)); ok {
		return v, true
	}
	return os.LookupEnv(legacyEnvName(flag))
}

// themeField describes one --theme-* flag: its name, help summary, and an
// accessor into the dialog.Theme it writes. The list is the single source for
// both flag registration (env.go) and docs metadata (meta.go).
type themeField struct {
	flag    string
	summary string
	get     func(*dialog.Theme) *string
}

var themeFields = []themeField{
	{"theme-accent", "title accent color (hex)", func(t *dialog.Theme) *string { return &t.Accent }},
	{"theme-border", "default border/focus color (hex)", func(t *dialog.Theme) *string { return &t.Border }},
	{"theme-danger", "danger variant color (hex)", func(t *dialog.Theme) *string { return &t.Danger }},
	{"theme-warning", "warning variant color (hex)", func(t *dialog.Theme) *string { return &t.Warning }},
	{"theme-base", "dark fg for warning focused button (hex)", func(t *dialog.Theme) *string { return &t.Base }},
	{"theme-surface", "dialog background (hex)", func(t *dialog.Theme) *string { return &t.Surface }},
	{"theme-text", "body text color (hex)", func(t *dialog.Theme) *string { return &t.Text }},
	{"theme-muted", "hint words / comment color (hex)", func(t *dialog.Theme) *string { return &t.Muted }},
	{"theme-rule", "title rule / scroll track color (hex)", func(t *dialog.Theme) *string { return &t.Rule }},
	{"theme-key", "hint key-binding color (hex)", func(t *dialog.Theme) *string { return &t.Key }},
	{"theme-field-border", "inner input box border (hex)", func(t *dialog.Theme) *string { return &t.FieldBorder }},
	{"theme-button-bg", "unselected button bg (hex)", func(t *dialog.Theme) *string { return &t.ButtonBg }},
	{"theme-button-fg", "unselected button fg (hex)", func(t *dialog.Theme) *string { return &t.ButtonFg }},
	{"theme-button-sel-bg", "selected button bg (hex)", func(t *dialog.Theme) *string { return &t.ButtonSelBg }},
	{"theme-button-sel-fg", "selected button fg (hex)", func(t *dialog.Theme) *string { return &t.ButtonSelFg }},
	{"theme-scroll-thumb", "scroll thumb color (hex)", func(t *dialog.Theme) *string { return &t.ScrollThumb }},
	{"theme-gauge", "jobs bar fill/caps/under-edge color (hex)", func(t *dialog.Theme) *string { return &t.Gauge }},
}

// registerTheme binds the --theme-* flags onto fs with TROUPE_*/ASK_* env
// fallbacks and returns the dialog.Theme they write into. Precedence is
// flag > env > built-in default: each flag's default is seeded from
// lookupThemeEnv (TROUPE_<FLAG>, falling back to ASK_<FLAG>) when either is
// set, so a passed flag overrides the env, the env overrides the built-in
// default, and an absent env (both prefixes) leaves the built-in default.
// Call before fs.Parse.
func registerTheme(fs *flag.FlagSet) *dialog.Theme {
	t := dialog.DefaultTheme()
	for _, tf := range themeFields {
		ptr := tf.get(&t)
		def := *ptr // built-in default from dialog.DefaultTheme()
		if v, ok := lookupThemeEnv(tf.flag); ok {
			def = v
		}
		fs.StringVar(ptr, tf.flag, def, tf.summary)
	}
	return &t
}

// common holds the cross-cutting flags every subcommand accepts.
type common struct {
	title   string
	width   int
	padding int
	inset   int
	measure bool
	// noFrame is --no-frame: drop the outer border (dialog Frameless).
	noFrame bool
	// hpad is --hpad: blank columns inside each side; <0 = default.
	hpad  int
	theme *dialog.Theme
	// resizeCmd is TROUPE_RESIZE_CMD (the live re-fit hook template, the
	// same contract jobs --follow honours), read at startup; empty: no hook.
	resizeCmd string
}

// hpadOpt is --hpad for the dialog options: nil when not given.
func (c *common) hpadOpt() *int {
	if c.hpad < 0 {
		return nil
	}
	return &c.hpad
}

// registerCommon binds the cross-cutting flags (--title/--width/--padding/
// --inset/--measure) plus the theme flags onto fs. Defaults mirror
// `ai-playbook input` so --measure heights match byte-for-byte.
func registerCommon(fs *flag.FlagSet) *common {
	c := &common{}
	fs.StringVar(&c.title, "title", "", "modal title")
	fs.IntVar(&c.width, "width", 50, "pane width for measurement/sizing")
	fs.IntVar(&c.padding, "padding", 1, "frame vertical padding rows")
	fs.IntVar(&c.inset, "inset", 1, "frame inter-section blank rows")
	fs.BoolVar(&c.measure, "measure", false, "print the rendered height and exit (no TUI)")
	fs.BoolVar(&c.noFrame, "no-frame", false, "no outer border (the host pane is the modal)")
	fs.IntVar(&c.hpad, "hpad", -1, "blank columns inside each side (default 2)")
	c.theme = registerTheme(fs)
	c.resizeCmd = os.Getenv(resizehook.Env)
	return c
}
