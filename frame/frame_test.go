package frame

// The port-fidelity contract tests (troupe v0.2): frame.go is a verbatim
// port of the chezmoi custom-builds pty-frame binary, and its CLI surface
// is the migration's whole risk — these tables pin the flag contract the
// live consumers (pick-common.zsh, backup-tm.zsh, the zellij picker
// scripts) were written against, so a drifted port fails here rather than
// live inside a picker float.

import (
	"io"
	"os"
	"strings"
	"testing"
)

func hex(s string) color { return parseHex(s) }

func TestParseHex(t *testing.T) {
	tests := []struct {
		in   string
		want color
	}{
		{"#1e1e2e", color{set: true, r: 0x1e, g: 0x1e, b: 0x2e}},
		{"1e1e2e", color{set: true, r: 0x1e, g: 0x1e, b: 0x2e}},    // bare hex accepted
		{" #a6e3a1 ", color{set: true, r: 0xa6, g: 0xe3, b: 0xa1}}, // trimmed
		{"", color{}},        // empty -> unset
		{"#fff", color{}},    // short form NOT accepted (6 digits only)
		{"#zzzzzz", color{}}, // non-hex -> unset
	}
	for _, tt := range tests {
		if got := parseHex(tt.in); got != tt.want {
			t.Errorf("parseHex(%q) = %+v, want %+v", tt.in, got, tt.want)
		}
	}
}

func TestColorSGR(t *testing.T) {
	c := hex("#a6e3a1")
	if got := c.fgSGR(); got != "38;2;166;227;161" {
		t.Errorf("fgSGR = %q", got)
	}
	if got := (color{}).fgSGR(); got != "39" {
		t.Errorf("unset fgSGR = %q, want default 39", got)
	}
	if got := (color{}).bgSGR(color{}); got != "49" {
		t.Errorf("unset bgSGR = %q, want default 49", got)
	}
	if got := (color{}).bgSGR(hex("#1e1e2e")); got != "48;2;30;30;46" {
		t.Errorf("bgSGR fallback = %q", got)
	}
	// Palette-indexed colors pass through as 38;5/48;5 so the TERMINAL's
	// own palette maps them (the diffnav VGA-blue lesson).
	if got := ansiColor(4).fgSGR(); got != "38;5;4" {
		t.Errorf("ansi fgSGR = %q", got)
	}
	if got := ansiColor(4).bgSGR(color{}); got != "48;5;4" {
		t.Errorf("ansi bgSGR = %q", got)
	}
}

func TestParseRemap(t *testing.T) {
	src, active, blur := parseRemap("#111111:#222222:#333333")
	if !src.set || !active.set || !blur.set || src.r != 0x11 || active.r != 0x22 || blur.r != 0x33 {
		t.Errorf("parseRemap triple = %+v %+v %+v", src, active, blur)
	}
	src, active, blur = parseRemap("#111111:#222222") // wrong arity -> all unset
	if src.set || active.set || blur.set {
		t.Error("parseRemap with 2 parts must return unset colors")
	}
}

// TestParseArgsFullSurface pins every flag the live consumers pass, in both
// `--flag val` and `--flag=val` spellings, plus the `--` child split.
func TestParseArgsFullSurface(t *testing.T) {
	cfg := parseArgs([]string{
		"--title", "Glyph Picker",
		"--title-file=/tmp/title",
		"--hints", "↵ open · esc cancel",
		"--bg=#181825",
		"--fg", "#cdd6f4",
		"--border-color=#313244",
		"--title-color", "#cba6f7",
		"--title-color-blur=#6c7086",
		"--rule-color", "#313244",
		"--focus-file=/tmp/focus",
		"--focus-remap", "#111111:#222222:#333333",
		"--focus-remap-cols=42",
		"--focus-remap-fg", "#444444",
		"--bare",
		"--tui",
		"--", "fzf", "--no-border", "--height=100%",
	})
	if cfg.title != "Glyph Picker" || cfg.titleFile != "/tmp/title" {
		t.Errorf("title/title-file = %q/%q", cfg.title, cfg.titleFile)
	}
	if cfg.hints != "↵ open · esc cancel" {
		t.Errorf("hints = %q", cfg.hints)
	}
	if cfg.bg != hex("#181825") || cfg.fg != hex("#cdd6f4") || cfg.border != hex("#313244") {
		t.Error("bg/fg/border-color mismatch")
	}
	if cfg.titleColor != hex("#cba6f7") || cfg.titleColorBlur != hex("#6c7086") || cfg.ruleColor != hex("#313244") {
		t.Error("title-color/title-color-blur/rule-color mismatch")
	}
	if cfg.focusFile != "/tmp/focus" {
		t.Errorf("focus-file = %q", cfg.focusFile)
	}
	if cfg.remapSrc != hex("#111111") || cfg.remapActive != hex("#222222") || cfg.remapBlur != hex("#333333") {
		t.Error("focus-remap triple mismatch")
	}
	if cfg.remapCols != 42 || cfg.remapFg != hex("#444444") {
		t.Errorf("focus-remap-cols/-fg = %d/%+v", cfg.remapCols, cfg.remapFg)
	}
	if !cfg.bare || !cfg.tui {
		t.Error("--bare/--tui not set")
	}
	wantChild := []string{"fzf", "--no-border", "--height=100%"}
	if len(cfg.child) != len(wantChild) {
		t.Fatalf("child = %v, want %v", cfg.child, wantChild)
	}
	for i := range wantChild {
		if cfg.child[i] != wantChild[i] {
			t.Fatalf("child = %v, want %v", cfg.child, wantChild)
		}
	}
}

// TestParseArgsLastWins: a repeated flag's LAST occurrence wins — the env
// seeding in internal/cli (envColorArgs) PREPENDS its injected flags and
// depends on exactly this to keep flag > env precedence.
func TestParseArgsLastWins(t *testing.T) {
	cfg := parseArgs([]string{"--bg=#111111", "--bg=#222222", "--", "true"})
	if cfg.bg != hex("#222222") {
		t.Errorf("bg = %+v, want the last occurrence (#222222)", cfg.bg)
	}
}

// TestParseArgsUnknownFlagsSkipped: unknown flags are silently ignored
// (the original binary's behavior — consumers rely on it being lenient).
func TestParseArgsUnknownFlagsSkipped(t *testing.T) {
	cfg := parseArgs([]string{"--future-flag", "--title", "T", "--", "true"})
	if cfg.title != "T" || len(cfg.child) != 1 {
		t.Errorf("unknown flag broke parsing: %+v", cfg)
	}
}

// TestParseArgsFlagsAfterDashDashBelongToChild: everything after the first
// `--` is the child's argv verbatim, even when it looks like frame flags.
func TestParseArgsFlagsAfterDashDashBelongToChild(t *testing.T) {
	cfg := parseArgs([]string{"--", "child", "--title", "not-ours"})
	if cfg.title != "" {
		t.Errorf("child's --title leaked into the frame config: %q", cfg.title)
	}
	if len(cfg.child) != 3 {
		t.Errorf("child = %v", cfg.child)
	}
}

// TestRunMissingChildIsUsageError: the wrapper-visible error contract —
// no `-- CMD` means exit 2 before any tty is touched (safe under test).
func TestRunMissingChildIsUsageError(t *testing.T) {
	if code := Run([]string{"--title", "T"}); code != 2 {
		t.Errorf("Run without a child = %d, want 2", code)
	}
}

// A zero-width rune belongs to the character before it. The variation
// selector U+FE0F is the one that matters to the pickers: "♻" followed by it
// is the colour emoji, "♻" alone is a monochrome text glyph. The compositor
// used to drop every zero-width rune ("good enough for fzf"), which turned
// every such emoji in a picker float into its text form on a terminal that
// has no per-codepoint font override.
func TestGridKeepsZeroWidthRunesOnTheirBase(t *testing.T) {
	g := newGrid(10, 1)
	g.feed([]byte("a♻️ b"))
	if got := g.cells[0][1]; got.r != '♻' || got.mark != "️" {
		t.Errorf("cell 1 = %q + mark %q, want ♻ + U+FE0F", got.r, got.mark)
	}
	if got := g.cells[0][0]; got.mark != "" {
		t.Errorf("cell 0 mark = %q, want none", got.mark)
	}
	// The selector takes no cell of its own: the next character follows on.
	if got := g.cells[0][2].r; got != ' ' {
		t.Errorf("cell 2 = %q, want the space after the emoji", got)
	}
	if got := g.cells[0][3].r; got != 'b' {
		t.Errorf("cell 3 = %q, want b", got)
	}
}

func TestGridZeroWidthRuneFollowsAWideBase(t *testing.T) {
	// A wide character occupies two cells; its mark goes on the base, not on
	// the trailer cell.
	g := newGrid(10, 1)
	g.feed([]byte("⚡️x")) // ⚡ is wide
	if got := g.cells[0][0]; got.r != '⚡' || got.mark != "️" {
		t.Errorf("base = %q + mark %q, want ⚡ + U+FE0F", got.r, got.mark)
	}
	if got := g.cells[0][1]; got.r != 0 || got.mark != "" {
		t.Errorf("trailer = %q + mark %q, want the empty trailer", got.r, got.mark)
	}
}

func TestGridZeroWidthRuneWithNoBaseIsDropped(t *testing.T) {
	g := newGrid(4, 1)
	g.feed([]byte("️a"))
	if got := g.cells[0][0]; got.r != 'a' || got.mark != "" {
		t.Errorf("cell 0 = %q + mark %q, want a with no mark", got.r, got.mark)
	}
}

func TestGridMarksAreBoundedAndClearedByOverwrite(t *testing.T) {
	g := newGrid(4, 1)
	g.feed([]byte("e" + "́́́́́́́́́́"))
	if n := len([]rune(g.cells[0][0].mark)); n > maxMarks {
		t.Errorf("mark holds %d runes, want at most %d", n, maxMarks)
	}
	g.feed([]byte("\rz"))
	if got := g.cells[0][0]; got.r != 'z' || got.mark != "" {
		t.Errorf("overwritten cell = %q + mark %q, want z with no mark", got.r, got.mark)
	}
}

// A marked character is drawn twice: with the row, as its bare base, and
// again after the row, at its own position, with its marks. Terminals do not
// agree on how wide "♻" + U+FE0F is — one cell or two — so writing it inline
// would shift everything after it on some of them, and a following cell
// written afterwards would wipe the second half of a two-cell emoji. Drawn
// last and re-anchored, it lands on its column either way, over the padding
// cell the pickers leave after it.
func TestBlitDrawsMarkedCellsLastAtTheirOwnColumn(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	g := newGrid(6, 1)
	g.feed([]byte("a♻️ bc"))
	a := &app{tty: w, g: g, rowOff: 3, colOff: 5}
	a.blit()
	w.Close()
	raw, _ := io.ReadAll(r)
	out := string(raw)

	// The row itself carries the base only, in order, with no selector.
	rowEnd := strings.Index(out, "\x1b[0m")
	if rowEnd < 0 {
		t.Fatalf("no row terminator in %q", out)
	}
	row := out[:rowEnd]
	if strings.Contains(row, "️") {
		t.Errorf("the row pass wrote the selector inline: %q", row)
	}
	if !strings.Contains(stripSGR(row), "a♻ bc") {
		t.Errorf("row pass = %q, want the bare characters in order", stripSGR(row))
	}
	// Then the marked cell again, at row 3, column 5+1.
	rest := out[rowEnd:]
	at := strings.Index(rest, "\x1b[3;6H")
	if at < 0 {
		t.Fatalf("no re-anchor to the marked cell's column in %q", rest)
	}
	if !strings.Contains(stripSGR(rest[at:]), "♻️") {
		t.Errorf("after the re-anchor: %q, want ♻ + U+FE0F", rest[at:])
	}
}

func TestBlitWritesAnUnmarkedRowOnce(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	g := newGrid(3, 1)
	g.feed([]byte("abc"))
	a := &app{tty: w, g: g, rowOff: 1, colOff: 1}
	a.blit()
	w.Close()
	raw, _ := io.ReadAll(r)
	if n := strings.Count(stripSGR(string(raw)), "a"); n != 1 {
		t.Errorf("an unmarked row was written %d times", n)
	}
}

// stripSGR removes colour sequences ("ESC [ … m"), leaving text and moves.
func stripSGR(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			if j < len(s) && s[j] == 'm' {
				i = j
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
