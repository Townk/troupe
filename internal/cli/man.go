// man.go renders cli's Commands/ThemeFlags/CrossCuttingFlags metadata as a
// single roff man(7) page (docs/man/troupe.1) — troupe gets ONE page
// covering every widget, since the whole surface is small enough to read in
// one sitting. It uses the troff-escaping primitives (EscapeInline/
// EscapeLine) inlined in escape.go from ai-playbook's internal/climeta.
// Output is deterministic — no timestamps, no map iteration — so
// regenerating the docs never produces a spurious diff (see cmd/docgen and
// the "docs" Makefile target).
package cli

import (
	"fmt"
	"strings"
)

// manDate is deliberately fixed (not the current date) so Man's output is
// byte-stable across regenerations; the committed docs/man/troupe.1 file
// must never churn just because time passed.
const manDate = ""

// renderFlagTP renders one FlagSpec as a .TP item: a \fB--name\fR (or
// \fB--name\fR \fI<arg>\fR for a value flag) tag, followed by its Summary and
// — when present — the TROUPE_<FLAG> environment name and its ASK_<FLAG>
// fallback.
func renderFlagTP(b *strings.Builder, f FlagSpec) {
	b.WriteString(".TP\n")
	tag := `\fB\-\-` + EscapeInline(f.Name) + `\fR`
	if f.Arg != "" {
		tag += ` \fI` + EscapeInline(f.Arg) + `\fR`
	}
	b.WriteString(tag)
	b.WriteString("\n")
	desc := f.Summary
	switch {
	case f.Env != "" && f.LegacyEnv != "":
		desc += " (environment: " + f.Env + ", falls back to " + f.LegacyEnv + ")"
	case f.Env != "":
		// A new env name with no `ask`-era ancestor (spec §4) — e.g. jobs'
		// --symbols-db/TROUPE_SYMBOLS_DB — has no ASK_* fallback to report.
		desc += " (environment: " + f.Env + ")"
	}
	b.WriteString(EscapeLine(desc))
	b.WriteString("\n")
}

// renderCommandSection renders one subcommand as a .SS subsection: its
// synopsis line, Summary, then a .TP item per flag (its own Flags first, the
// cross-cutting flags are documented once globally — see FLAGS below).
func renderCommandSection(b *strings.Builder, c Command) {
	fmt.Fprintf(b, ".SS \"troupe %s\"\n", EscapeInline(c.Name))
	synopsis := "troupe " + c.Name
	if c.Args != "" {
		synopsis += " " + c.Args
	}
	synopsis += " [flags]"
	b.WriteString(".PP\n")
	b.WriteString(`\fB` + EscapeInline(synopsis) + `\fR` + "\n")
	b.WriteString(".PP\n")
	b.WriteString(EscapeLine(c.Summary) + "\n")
	if len(c.Flags) == 0 {
		return
	}
	for _, f := range c.Flags {
		renderFlagTP(b, f)
	}
}

// Man renders the standalone troupe(1) man page. Output is deterministic:
// calling Man() twice returns byte-identical text, so the committed
// docs/man/troupe.1 file never churns on regeneration.
func Man() string {
	var b strings.Builder

	fmt.Fprintf(&b, ".TH TROUPE 1 \"%s\" \"troupe\" \"User Commands\"\n", manDate)

	b.WriteString(".SH NAME\n")
	b.WriteString(EscapeInline("troupe - themed terminal widgets for scripts (confirm/line/text/choose/form/jobs)") + "\n")

	b.WriteString(".SH SYNOPSIS\n")
	b.WriteString(`\fBtroupe\fR \fICOMMAND\fR [\fIARGS\fR ...] [\fIFLAGS\fR ...]` + "\n")

	b.WriteString(".SH DESCRIPTION\n")
	b.WriteString(EscapeLine(
		"troupe exposes a set of themed dialog widgets as a standalone tool for",
	) + "\n")
	b.WriteString(EscapeLine(
		"shell scripts. Its contract is pure I/O: the submitted value (if any) goes",
	) + "\n")
	b.WriteString(EscapeLine(
		"to stdout and nothing else, diagnostics go to stderr, and the exit code",
	) + "\n")
	b.WriteString(EscapeLine(
		"reports the outcome — see EXIT CODES below.",
	) + "\n")

	b.WriteString(".SH COMMANDS\n")
	for _, c := range Commands {
		renderCommandSection(&b, c)
	}

	b.WriteString(".SH \"FLAGS (every subcommand)\"\n")
	b.WriteString(".PP\n")
	b.WriteString(EscapeLine(
		"Every subcommand except jobs additionally accepts (jobs has no",
	) + "\n")
	b.WriteString(EscapeLine(
		"--title/--padding/--inset; its own --width/--measure are documented",
	) + "\n")
	b.WriteString(EscapeLine("under \"troupe jobs\" above):") + "\n")
	for _, f := range CrossCuttingFlags() {
		renderFlagTP(&b, f)
	}
	b.WriteString(".PP\n")
	b.WriteString(EscapeLine(
		"Live re-fit: when TROUPE_RESIZE_CMD is set (read once at startup), the dialog",
	) + "\n")
	b.WriteString(EscapeLine(
		"widgets run it via 'sh -c' whenever an update changes their full-frame height",
	) + "\n")
	b.WriteString(EscapeLine(
		"from the one last reported (initially the height --measure prints), with %h/%w",
	) + "\n")
	b.WriteString(EscapeLine(
		"replaced by the new frame height and width — e.g. a form moving between fields",
	) + "\n")
	b.WriteString(EscapeLine(
		"of different heights. The command should return once the host's resize has",
	) + "\n")
	b.WriteString(EscapeLine(
		"settled: until it does (at most 3 s; a failure also ends the wait) the dialog",
	) + "\n")
	b.WriteString(EscapeLine(
		"keeps drawing its previous frame, then shows the new state. Keys typed meanwhile",
	) + "\n")
	b.WriteString(EscapeLine(
		"are applied, not lost. At startup nothing is drawn until the pane is sized and",
	) + "\n")
	b.WriteString(EscapeLine(
		"any first re-fit returns. It never fires after submit/cancel.",
	) + "\n")
	b.WriteString(EscapeLine(
		"With --no-frame there is no border to show half-drawn, so nothing is held:",
	) + "\n")
	b.WriteString(EscapeLine(
		"each state is drawn at once while the command runs (one at a time; a change",
	) + "\n")
	b.WriteString(EscapeLine(
		"made meanwhile is reported, at the newest height, when it returns).",
	) + "\n")

	b.WriteString(".SH THEMING\n")
	b.WriteString(".PP\n")
	b.WriteString(EscapeLine(
		"Every --theme-* flag has a TROUPE_<FLAG> environment fallback, so a script",
	) + "\n")
	b.WriteString(EscapeLine(
		"can export the palette once instead of passing it on every invocation. When",
	) + "\n")
	b.WriteString(EscapeLine(
		"TROUPE_<FLAG> is unset, the matching ASK_<FLAG> variable is tried next — the",
	) + "\n")
	b.WriteString(EscapeLine(
		"prefix ai-playbook's `ask` binary used — so existing exports keep working.",
	) + "\n")
	b.WriteString(".PP\n")
	b.WriteString(EscapeLine("Precedence: flag > TROUPE_<FLAG> > ASK_<FLAG> > built-in default.") + "\n")
	b.WriteString(".PP\n")
	b.WriteString(EscapeLine(
		"A SET-but-empty TROUPE_<FLAG> (or ASK_<FLAG>, when TROUPE_<FLAG> is unset)",
	) + "\n")
	b.WriteString(EscapeLine(
		"variable deliberately overrides the default with the empty string: presence wins, not non-emptiness.",
	) + "\n")
	b.WriteString(EscapeLine(
		"Exporting 'TROUPE_THEME_ACCENT=\"\"' intentionally blanks that color; leaving",
	) + "\n")
	b.WriteString(EscapeLine(
		"the variable unset (not exported at all) keeps the built-in default (or",
	) + "\n")
	b.WriteString(EscapeLine("falls through to ASK_<FLAG>).") + "\n")
	for _, f := range ThemeFlags() {
		renderFlagTP(&b, f)
	}

	b.WriteString(".SH \"FLAG PARSING\"\n")
	b.WriteString(".PP\n")
	b.WriteString(EscapeLine(
		"Flags may appear before OR after a subcommand's positional argument(s) —",
	) + "\n")
	b.WriteString(EscapeLine(
		"e.g. both 'troupe confirm --danger \"Delete?\"' and 'troupe confirm \"Delete?\"",
	) + "\n")
	b.WriteString(EscapeLine("--danger' are equivalent.") + "\n")
	b.WriteString(".PP\n")
	b.WriteString(EscapeLine(
		"A bare '--' terminates flag parsing: everything after the FIRST '--' is",
	) + "\n")
	b.WriteString(EscapeLine(
		"taken verbatim as positional arguments and never re-parsed as a flag.",
	) + "\n")
	b.WriteString(".PP\n")
	b.WriteString(EscapeLine(
		"A flag that needs a value which itself starts with '-' (or is exactly",
	) + "\n")
	b.WriteString(EscapeLine(
		"'--') MUST use the '--flag=value' form, e.g. '--negative=--weird'. The",
	) + "\n")
	b.WriteString(EscapeLine(
		"space form ('--flag -value') does NOT work — the dashed word is parsed as",
	) + "\n")
	b.WriteString(EscapeLine("its own flag (or positional) and the command errors loudly.") + "\n")

	b.WriteString(".SH \"EXIT CODES\"\n")
	b.WriteString(".TP\n")
	b.WriteString(`\fB0\fR` + "\n")
	b.WriteString(EscapeLine("Submit / affirmative answer.") + "\n")
	b.WriteString(".TP\n")
	b.WriteString(`\fB1\fR` + "\n")
	b.WriteString(EscapeLine(
		"confirm's negative answer, OR any other non-usage runtime widget failure —",
	) + "\n")
	b.WriteString(EscapeLine(
		"the two are indistinguishable by exit code alone (a runtime failure reuses",
	) + "\n")
	b.WriteString(EscapeLine(
		"exit 1 rather than inventing a new code). This is the safe",
	) + "\n")
	b.WriteString(EscapeLine(
		"direction for shell idioms like 'if troupe confirm \"...\"; then': both a",
	) + "\n")
	b.WriteString(EscapeLine(
		"genuine \"No\" and an unexpected failure take the same false branch. A",
	) + "\n")
	b.WriteString(EscapeLine("script that must tell them apart should check stderr.") + "\n")
	b.WriteString(".TP\n")
	b.WriteString(`\fB130\fR` + "\n")
	b.WriteString(EscapeLine("Cancelled (Esc / Ctrl-C).") + "\n")
	b.WriteString(".TP\n")
	b.WriteString(`\fB2\fR` + "\n")
	b.WriteString(EscapeLine(
		"Usage error (unknown subcommand/flag, malformed --spec/stdin JSON form",
	) + "\n")
	b.WriteString(EscapeLine("spec), or no controlling terminal is reachable.") + "\n")

	b.WriteString(".SH EXAMPLES\n")
	examples := []string{
		`troupe confirm "Delete the branch?" --danger`,
		`name=$(troupe line "Your name" --value "$USER")`,
		`notes=$(troupe text "Release notes")`,
		`env=$(troupe choose "Target environment" staging production)`,
		`troupe form --spec ./fields.json --json`,
	}
	for i, ex := range examples {
		if i > 0 {
			b.WriteString(".PP\n")
		}
		b.WriteString(".nf\n")
		b.WriteString(EscapeLine(ex))
		b.WriteString("\n.fi\n")
	}

	return b.String()
}
