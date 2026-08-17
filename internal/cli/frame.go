package cli

import (
	"os"
	"strings"

	"github.com/Townk/troupe/frame"
	"github.com/Townk/troupe/timeline"
)

// frameColorFlags / timelineColorFlags are the two ported widgets' color
// flags — the ones the env fallback below may seed. Non-color flags
// (--title, --hints, --bare, --focus-file, …) are call-site data, not
// theme, and deliberately have no env form.
var frameColorFlags = []string{
	"bg", "fg", "border-color", "title-color", "title-color-blur", "rule-color",
}

var timelineColorFlags = []string{
	"active-bg", "inactive-bg", "key-fg", "hint-fg", "title-fg", "sep-fg",
}

// envColorArgs prepends `--<flag>=<value>` for each listed color flag that
// is (a) not already present in args before the first bare `--` (frame's
// `--` starts the child command — flags after it belong to the child) and
// (b) set in the environment as <prefix>_<FLAG> (dashes → underscores,
// upper-cased: TROUPE_FRAME_BORDER_COLOR). PREPENDED, not appended: both
// widgets' parsers are last-wins, so an explicit flag in args still
// overrides the env seed — the same flag > env > default precedence as the
// dialog verbs' registerTheme, just injected from outside because the
// ported parsers own their argv (kept verbatim, troupe v0.2). Env names
// are scoped per widget (TROUPE_FRAME_*/TROUPE_TIMELINE_*), NOT
// TROUPE_THEME_* — these are widget-local colors, not dialog theme tokens,
// and e.g. a future dialog --theme-bg would collide with frame's --bg
// under a shared prefix. No ASK_* fallback: the originals never read env.
func envColorArgs(prefix string, colorFlags, args []string) []string {
	present := func(name string) bool {
		for _, a := range args {
			if a == "--" {
				return false
			}
			if a == "--"+name || strings.HasPrefix(a, "--"+name+"=") {
				return true
			}
		}
		return false
	}
	var injected []string
	for _, name := range colorFlags {
		if present(name) {
			continue
		}
		env := prefix + "_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
		if v, ok := os.LookupEnv(env); ok && v != "" {
			injected = append(injected, "--"+name+"="+v)
		}
	}
	return append(injected, args...)
}

// runFrameCmd / runTimelineCmd hand through to the ported widgets (troupe
// v0.2, verbatim from chezmoi custom-builds pty-frame and tm-timeline):
// both parse their own flags — frame's hand-rolled parseArgs must see the
// argv shape untouched (its `--` splits frame flags from the child
// command, a different contract than the dialog verbs' permuting parse()),
// and timeline's ExitOnError FlagSet reproduces the original binary's
// usage behavior. The only cli-layer addition is the env color seeding
// above.
func runFrameCmd(args []string) int {
	if wantsHelp(args) {
		commandUsageByName(os.Stdout, "frame")
		return exitOK
	}
	return frame.Run(envColorArgs("TROUPE_FRAME", frameColorFlags, args))
}

func runTimelineCmd(args []string) int {
	if wantsHelp(args) {
		commandUsageByName(os.Stdout, "timeline")
		return exitOK
	}
	return timeline.Run(envColorArgs("TROUPE_TIMELINE", timelineColorFlags, args))
}

// wantsHelp reports a leading -h/--help/help — the ported parsers ignore
// unknown flags (frame) or ExitOnError (timeline), so house help is
// answered here in the wrapper before the argv reaches them.
func wantsHelp(args []string) bool {
	return len(args) > 0 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help")
}
