package cli

import (
	"flag"
	"fmt"
	"io"
	"text/tabwriter"
)

// FlagSpec is one documented flag of a subcommand: its long name (without the
// leading --), an Arg metavar ("" for boolean flags), a one-line Summary, the
// primary TROUPE_* env var name ("" when the flag has none), and LegacyEnv,
// the ASK_* fallback name (ai-playbook/`ask`'s original prefix — spec §4:
// TROUPE_<X> is resolved first, then ASK_<X>; "" whenever Env is "").
type FlagSpec struct {
	Name      string
	Arg       string
	Summary   string
	Env       string
	LegacyEnv string
}

// Command is the documentation metadata for one `troupe` subcommand. troupe's
// docgen generates the man page and completion from this table — keep it in
// sync with the per-subcommand flag sets.
type Command struct {
	Name    string
	Summary string
	Args    string // positional-argument usage, e.g. `"Pick one" <item>...`
	Flags   []FlagSpec

	// CrossCutting overrides the flags appended after Flags in `troupe
	// <cmd> -h` and the zsh completion (commandUsage/zshCommandFunc) — NOT
	// the man page's global "every subcommand" section, which documents the
	// common case in prose. nil uses the standard cross-cutting set
	// (title/width/padding/inset/measure — every dialog widget). jobs sets
	// this to an empty (non-nil) slice: it has no --title/--padding/--inset,
	// and its own --width/--measure already live in Flags (spec §6).
	CrossCutting []FlagSpec
}

// crossCutting returns the flags commandUsage/zshCommandFunc append after a
// command's own Flags: c.CrossCutting when set (including explicitly
// empty), else the standard cross-cutting set.
func (c Command) crossCutting() []FlagSpec {
	if c.CrossCutting != nil {
		return c.CrossCutting
	}
	return crossCuttingFlags
}

// Commands is the ordered subcommand table. It is the data source for help text
// and (in A2) man/completion generation.
var Commands = []Command{
	{
		Name:    "confirm",
		Summary: "yes/no dialog; the exit code is the answer (0 yes, 1 no, 130 cancel)",
		Args:    `"Prompt"`,
		Flags: []FlagSpec{
			{Name: "danger", Summary: "danger variant (forces default=negative)"},
			{Name: "warning", Summary: "warning variant"},
			{Name: "affirmative", Arg: "<label>", Summary: "affirmative button label (default Yes)"},
			{Name: "negative", Arg: "<label>", Summary: "negative button label (default No)"},
			{Name: "default", Arg: "affirmative|negative", Summary: "default focus (default affirmative)"},
			{Name: "print", Summary: "also print yes/no to stdout"},
		},
	},
	{
		Name:    "line",
		Summary: "one-line input; the submitted value is printed to stdout",
		Args:    `"Prompt"`,
		Flags: []FlagSpec{
			{Name: "value", Arg: "<v>", Summary: "initial value"},
			{Name: "placeholder", Arg: "<p>", Summary: "placeholder text"},
			{Name: "icon", Arg: "<glyph>", Summary: "prompt-column glyph override"},
		},
	},
	{
		Name:    "text",
		Summary: "multi-line editor; the submitted value is printed to stdout",
		Args:    `"Prompt"`,
		Flags: []FlagSpec{
			{Name: "value", Arg: "<v>", Summary: "initial value"},
			{Name: "height", Arg: "<rows>", Summary: "editor viewport rows (default 10)"},
			{Name: "icon", Arg: "<glyph>", Summary: "prompt-column glyph override"},
		},
	},
	{
		Name:    "choose",
		Summary: "select from items; selection printed to stdout (--multi one per line)",
		Args:    `"Prompt" <item>...`,
		Flags: []FlagSpec{
			{Name: "multi", Summary: "allow multiple selections (one per line)"},
			{Name: "other", Arg: "<label>", Summary: "enable a free-text entry row"},
		},
	},
	{
		Name:    "form",
		Summary: "multi-field form from a JSON spec; key=value lines (or --json)",
		Args:    "",
		Flags: []FlagSpec{
			{Name: "spec", Arg: "<file>", Summary: "JSON spec file; omit to read stdin"},
			{Name: "json", Summary: "emit one JSON object instead of key=value lines"},
		},
	},
	{
		Name:    "jobs",
		Summary: "the task dashboard; a selected action prints one line (empty on dismiss)",
		Args:    "",
		// jobs has no --title/--padding/--inset (its frame chrome is fixed);
		// --width/--measure are listed directly rather than via the shared
		// cross-cutting set (see CrossCutting below).
		Flags: []FlagSpec{
			{Name: "state-root", Arg: "<dir>", Summary: "job-runner state directory (one subdir per job)"},
			{Name: "symbols-db", Arg: "<file>", Summary: "Nerd Font symbols database for glyph:<name> icon resolution", Env: jobsSymbolsDBEnv},
			{Name: "width", Arg: "<cols>", Summary: "pane width for measurement/sizing"},
			{Name: "measure", Summary: "print the rendered height for the current live-task count and exit (no TUI)"},
			{Name: "launched-height", Arg: "<n>", Summary: "full-frame height the popup was launched at; on divergence, quit with the resize action (0/absent: never; ignored with --follow)"},
			{Name: "select", Arg: "<id>", Summary: "job id to start the cursor on, if still live (resize relaunch cursor preservation)"},
			{Name: "follow", Summary: "long-lived mode: cancel/logs stream to stdout without quitting (ESC/q exits); ignores --launched-height; honors TROUPE_RESIZE_CMD (opaque %h/%w resize-hook command, run on a debounced height change)"},
			{Name: "no-frame", Summary: "render without the dashboard's own rounded border — for pane hosts (e.g. a tmux floating pane) whose own chrome already frames the content; --width becomes the exact total content width (no −2 for borders)"},
			{Name: "fill-height", Arg: "<rows>", Summary: "pad the render with background rows above the footer to exactly this many total rows — pins the hints to the bottom of a fixed-height pane host (0: no padding)"},
		},
		CrossCutting: []FlagSpec{},
	},
	{
		Name:    "frame",
		Summary: "titled box + footer chrome composited around a child TUI in a sub-pty (the pickers' float frame; ported from pty-frame)",
		Args:    "-- <cmd>...",
		Flags: []FlagSpec{
			{Name: "title", Arg: "<t>", Summary: "static pane title in the ▓▓▓ header"},
			{Name: "title-file", Arg: "<file>", Summary: "file re-read live for a dynamic title"},
			{Name: "hints", Arg: "<line>", Summary: "pre-colored footer hints line (frame owns only position + background)"},
			{Name: "bg", Arg: "<hex>", Summary: "frame background", Env: "TROUPE_FRAME_BG"},
			{Name: "fg", Arg: "<hex>", Summary: "default foreground", Env: "TROUPE_FRAME_FG"},
			{Name: "border-color", Arg: "<hex>", Summary: "outer box color", Env: "TROUPE_FRAME_BORDER_COLOR"},
			{Name: "title-color", Arg: "<hex>", Summary: "title color while the pane is focused", Env: "TROUPE_FRAME_TITLE_COLOR"},
			{Name: "title-color-blur", Arg: "<hex>", Summary: "title color while unfocused (with --focus-file)", Env: "TROUPE_FRAME_TITLE_COLOR_BLUR"},
			{Name: "rule-color", Arg: "<hex>", Summary: "header rule color", Env: "TROUPE_FRAME_RULE_COLOR"},
			{Name: "focus-file", Arg: "<file>", Summary: "focus-state file polled to swap active/blurred chrome"},
			{Name: "focus-remap", Arg: "<src:active:blur>", Summary: "remap a child bg color (hex triple) by focus state"},
			{Name: "focus-remap-cols", Arg: "<n>", Summary: "column band the focus remap scans around"},
			{Name: "focus-remap-fg", Arg: "<hex>", Summary: "fg override applied with the focus remap"},
			{Name: "bare", Summary: "lens mode: no box/rule — title row only, child at full pane width"},
			{Name: "tui", Summary: "child is a full-screen TUI owning its chrome (stdin/stdout are the sub-pty), not an fzf-style filter"},
		},
		CrossCutting: []FlagSpec{},
	},
	{
		Name:         "input",
		Summary:      "the `ai-playbook input` compat surface (--type confirm|line|text|choose|form; US/RS form spec) — shell input:: shims speak this; new callers use the verbs above",
		Args:         "--type <widget> [input flags]",
		Flags:        []FlagSpec{},
		CrossCutting: []FlagSpec{},
	},
	{
		Name:    "timeline",
		Summary: "the scrub-session timeline pane (ported from tm-timeline)",
		Args:    "<session-dir>",
		Flags: []FlagSpec{
			{Name: "active-bg", Arg: "<hex>", Summary: "highlight bg while focused", Env: "TROUPE_TIMELINE_ACTIVE_BG"},
			{Name: "inactive-bg", Arg: "<hex>", Summary: "highlight bg while unfocused", Env: "TROUPE_TIMELINE_INACTIVE_BG"},
			{Name: "key-fg", Arg: "<hex>", Summary: "footer key color", Env: "TROUPE_TIMELINE_KEY_FG"},
			{Name: "hint-fg", Arg: "<hex>", Summary: "footer hint color", Env: "TROUPE_TIMELINE_HINT_FG"},
			{Name: "title-fg", Arg: "<hex>", Summary: "pane title color", Env: "TROUPE_TIMELINE_TITLE_FG"},
			{Name: "sep-fg", Arg: "<hex>", Summary: "separator rule color", Env: "TROUPE_TIMELINE_SEP_FG"},
		},
		CrossCutting: []FlagSpec{},
	},
}

// crossCuttingFlags documents the flags every subcommand accepts.
var crossCuttingFlags = []FlagSpec{
	{Name: "title", Arg: "<t>", Summary: "modal title"},
	{Name: "width", Arg: "<cols>", Summary: "pane width for measurement/sizing"},
	{Name: "padding", Arg: "<rows>", Summary: "frame vertical padding rows"},
	{Name: "inset", Arg: "<rows>", Summary: "frame inter-section blank rows"},
	{Name: "measure", Summary: "print the rendered height and exit (no TUI)"},
	{Name: "no-frame", Summary: "no outer border (the host pane is the modal)"},
	{Name: "hpad", Arg: "<cols>", Summary: "blank columns inside each side (default 2)"},
}

// ThemeFlags returns the --theme-* flags, each carrying its TROUPE_* env name
// and ASK_* fallback, as documentation metadata. Exported for docgen.
func ThemeFlags() []FlagSpec {
	out := make([]FlagSpec, len(themeFields))
	for i, tf := range themeFields {
		out[i] = FlagSpec{Name: tf.flag, Arg: "<hex>", Summary: tf.summary, Env: envName(tf.flag), LegacyEnv: legacyEnvName(tf.flag)}
	}
	return out
}

// CrossCuttingFlags returns a copy of the cross-cutting flag metadata. Exported
// for docgen.
func CrossCuttingFlags() []FlagSpec {
	out := make([]FlagSpec, len(crossCuttingFlags))
	copy(out, crossCuttingFlags)
	return out
}

// usage writes the top-level help to w.
func usage(w io.Writer) {
	fmt.Fprintln(w, "troupe — themed terminal widgets for scripts (confirm/line/text/choose/form/jobs/frame/timeline)")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  troupe <command> [args] [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, c := range Commands {
		fmt.Fprintf(tw, "  %s\t%s\n", c.Name, c.Summary)
	}
	tw.Flush()
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Exit codes: 0 submit/affirmative · 1 confirm-negative · 130 cancel · 2 usage error")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Every dialog subcommand (confirm/line/text/choose/form) also accepts --title/")
	fmt.Fprintln(w, "--padding/--inset/--hpad/--width/--measure/--no-frame and the --theme-* flags (each with a")
	fmt.Fprintln(w, "TROUPE_<FLAG> environment fallback, then ASK_<FLAG>; flag > env > default).")
	fmt.Fprintln(w, "jobs has its own --width/--measure; frame and timeline are ported pane widgets")
	fmt.Fprintln(w, "with their own flags — their color flags fall back to TROUPE_FRAME_*/")
	fmt.Fprintln(w, "TROUPE_TIMELINE_* (see 'troupe <command> -h').")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Run 'troupe <command> -h' for a command's flags, or 'troupe --version'.")
}

// commandUsage writes a subcommand's help (its own flags) to w.
func commandUsage(w io.Writer, fs *flag.FlagSet) {
	commandUsageByName(w, fs.Name())
}

// commandUsageByName is the FlagSet-free form — frame/timeline parse their
// own argv (ported parsers, no cli FlagSet) but still get house help.
func commandUsageByName(w io.Writer, name string) {
	var cmd *Command
	for i := range Commands {
		if Commands[i].Name == name {
			cmd = &Commands[i]
			break
		}
	}
	if cmd == nil {
		return
	}
	line := "troupe " + cmd.Name
	if cmd.Args != "" {
		line += " " + cmd.Args
	}
	line += " [flags]"
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  "+line)
	fmt.Fprintln(w)
	fmt.Fprintln(w, cmd.Summary)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	writeFlag := func(f FlagSpec) {
		name := "--" + f.Name
		if f.Arg != "" {
			name += " " + f.Arg
		}
		fmt.Fprintf(tw, "  %s\t%s\n", name, f.Summary)
	}
	for _, f := range cmd.Flags {
		writeFlag(f)
	}
	for _, f := range cmd.crossCutting() {
		writeFlag(f)
	}
	tw.Flush()
}
