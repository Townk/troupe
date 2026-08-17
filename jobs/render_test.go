package jobs

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"testing"

	"github.com/clipperhouse/displaywidth"

	"github.com/Townk/troupe/dialog"
	"github.com/Townk/troupe/theme"
)

var ansiRE = regexp.MustCompile("\x1b\\[[0-9;]*m")

func strip(s string) string { return ansiRE.ReplaceAllString(s, "") }

// testIcon is the icon rune the fixtures below resolve "glyph:tick" to.
const testIcon = '' // nf-fa-check

func testResolver() IconResolver {
	return NewStaticResolver(map[string]rune{"tick": testIcon})
}

// --- renderBar: the bar/cap contract, pinned exactly (spec §6) -------------

func TestRenderBar(t *testing.T) {
	th := dialog.DefaultTheme()
	tests := []struct {
		name string
		pct  float64
		barW int
		want string
	}{
		// --- no visible fill: the FULL frame (left cap, baseline, right
		// cap) — the user's approved contract after the live missing-cap
		// bug ("bars must show BOTH caps at 0%/low percents").
		{
			name: "0% is the full frame: both caps around the baseline",
			pct:  0.0, barW: 10,
			want: string(barCapLeft) + strings.Repeat(string(barBaseGlyph), 8) + string(barCapRight),
		},
		{
			name: "indeterminate renders like 0%",
			pct:  -1, barW: 10,
			want: string(barCapLeft) + strings.Repeat(string(barBaseGlyph), 8) + string(barCapRight),
		},
		{
			name: "just-started fractional pct that rounds to 0 fill is still the full frame",
			pct:  0.4, barW: 35, // round(0.004*35)=0 filled cells
			want: string(barCapLeft) + strings.Repeat(string(barBaseGlyph), 33) + string(barCapRight),
		},
		{
			name: "small integer pct that rounds to 0 fill under a ratcheted bar: full frame too",
			pct:  1.0, barW: 35, // round(0.35)=0 filled cells
			want: string(barCapLeft) + strings.Repeat(string(barBaseGlyph), 33) + string(barCapRight),
		},
		// Degenerate widths: too narrow for the full frame, caps win over
		// baseline, and the LEFT cap wins the last cell (the frame reads
		// left-to-right as "not started").
		{
			name: "barW=2 with no fill is both caps, no baseline",
			pct:  0.0, barW: 2,
			want: string(barCapLeft) + string(barCapRight),
		},
		{
			name: "barW=1 with no fill is just the left cap",
			pct:  0.0, barW: 1,
			want: string(barCapLeft),
		},
		{
			name: "barW=1 with a 0-fill partial pct also renders the left cap (same no-fill frame)",
			pct:  0.4, barW: 1,
			want: string(barCapLeft),
		},
		// --- partial fill: fill eats the left cap, right cap survives ---
		{
			name: "partial fill: fill + baseline + right cap",
			pct:  57.2, barW: 28, // round(0.572*28)=16 fill, 11 baseline, 1 cap
			want: strings.Repeat(string(barFillGlyph), 16) + strings.Repeat(string(barBaseGlyph), 11) + string(barCapRight),
		},
		{
			name: "small partial fill",
			pct:  10.0, barW: 28, // round(0.10*28)=3 fill, 24 baseline, 1 cap
			want: strings.Repeat(string(barFillGlyph), 3) + strings.Repeat(string(barBaseGlyph), 24) + string(barCapRight),
		},
		// --- nearly done: rounding UP to filled==barW must not read as done
		// (the symmetric regression) — one cell is always reserved for the
		// right cap below 100%.
		{
			name: "nearly-done: 99.9% rounds up to fill the whole bar, right cap still shows",
			pct:  99.9, barW: 10, // round(9.99)=10=barW -> reserve one cell: 9 fill, 1 cap
			want: strings.Repeat(string(barFillGlyph), 9) + string(barCapRight),
		},
		{
			name: "nearly-done: barW=1 with pct<100 that rounds to a filled cell is just the right cap",
			pct:  99.9, barW: 1, // round(0.999)=1=barW -> would misfire into solid fill
			want: string(barCapRight),
		},
		{
			name: "barW=1 at exactly 50% still isn't done (round-half-up would also misfire)",
			pct:  50.0, barW: 1, // round(0.5)=1=barW under Go's round-half-away-from-zero
			want: string(barCapRight),
		},
		// --- done: solid fill, no caps ---
		{
			name: "100% is solid fill, no caps",
			pct:  100.0, barW: 10,
			want: strings.Repeat(string(barFillGlyph), 10),
		},
		{
			name: "true 100% at barW=1 is still solid fill (the boundary the near-done fix must not blur)",
			pct:  100.0, barW: 1,
			want: string(barFillGlyph),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := strip(renderBar(tt.pct, tt.barW, th))
			if got != tt.want {
				t.Errorf("renderBar(%v, %d):\n got  %q\n want %q", tt.pct, tt.barW, got, tt.want)
			}
		})
	}
}

// TestRenderBarRightCapPresentAcrossEveryState pins the cap-presence rule
// once, per entry state, at a bar width (35) where a task's early percents
// round down to 0 filled cells — exactly where the live missing-cap bug hid.
// The approved contract: NO visible fill (indeterminate, 0%, or a real pct
// whose rounded fill is 0 cells) renders the FULL frame — BOTH caps; any
// visible partial fill keeps only the right cap (the fill ate the left one);
// 100% renders with neither (solid fill). The right cap is therefore present
// for every pct below 100 at this width — it never disappears mid-task.
func TestRenderBarRightCapPresentAcrossEveryState(t *testing.T) {
	th := dialog.DefaultTheme()
	tests := []struct {
		name         string
		pct          float64
		barW         int
		wantLeftCap  bool
		wantRightCap bool
	}{
		{"indeterminate", -1, 35, true, true},
		{"0%", 0.0, 35, true, true},
		{"0.4% (just started, rounds to 0 fill: still the full frame)", 0.4, 35, true, true},
		{"1% (still rounds to 0 fill under the ratchet)", 1.0, 35, true, true},
		{"57.2% (ordinary fractional fill)", 57.2, 35, false, true},
		{"95% (ordinary integer fill, still short of solid)", 95.0, 35, false, true},
		{"100% (solid fill, no caps)", 100.0, 35, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := strip(renderBar(tt.pct, tt.barW, th))
			if hasLeft := strings.ContainsRune(got, barCapLeft); hasLeft != tt.wantLeftCap {
				t.Errorf("renderBar(%v, %d) left cap present=%v, want %v: %q", tt.pct, tt.barW, hasLeft, tt.wantLeftCap, got)
			}
			if hasRight := strings.ContainsRune(got, barCapRight); hasRight != tt.wantRightCap {
				t.Errorf("renderBar(%v, %d) right cap present=%v, want %v: %q", tt.pct, tt.barW, hasRight, tt.wantRightCap, got)
			}
		})
	}
}

// TestFormatPercent pins decision b: integer-valued percents render with no
// decimal, fractional percents render one decimal. pct>=100 always clamps to
// "100%" with no decimal, regardless of fractional input — 100% never
// carries a decimal, and "99.9%" (5 cells) is the widest text below it.
func TestFormatPercent(t *testing.T) {
	tests := []struct {
		pct  float64
		want string
	}{
		{0.0, "0%"},
		{57.2, "57.2%"},
		{10.0, "10%"},
		{99.9, "99.9%"},
		{100.0, "100%"},
		{100, "100%"},
		{105.0, "100%"}, // clamped: overshoot still renders "100%"
		{-1, indeterminatePercent},
	}
	for _, tt := range tests {
		if got := formatPercent(tt.pct); got != tt.want {
			t.Errorf("formatPercent(%v) = %q, want %q", tt.pct, got, tt.want)
		}
	}
}

// --- entryLines: the 3-row entry contract, pinned exactly for all three
// approved mock scenarios (single/no-cursor, multi/cursor, overflow). -------

// TestEntryLinesSingleNoCursor pins the title-aligned gutter (no left margin
// of its own — the gutter fix: the entry starts at the same body column the
// title's "▓▓▓" sits at, so single-task rows go straight from the frame
// inset to the icon) and the shared-field percent contract: the field width
// passed to computeCols (here 2, "0%"'s own width) is what the bar's width
// is sized against — no more per-row flex.
func TestEntryLinesSingleNoCursor(t *testing.T) {
	th := dialog.DefaultTheme()
	innerW := dialog.InnerWidth(50)    // 44
	c := computeCols(innerW, false, 2) // hasCursor=false, fieldW=2 ("0%"): prefix=3, barW=37

	job := Job{Title: "Sync repo", Message: "", Percent: 0.0, Icon: "glyph:tick"}
	lines := entryLines(job, 1, false, c, innerW, th, testResolver())
	got := [3]string{strip(lines[0]), strip(lines[1]), strip(lines[2])}

	wantMsg := strings.Repeat(" ", 3) + "1. Sync repo"
	wantBar := string(testIcon) + strings.Repeat(" ", 2) +
		string(barCapLeft) + strings.Repeat(string(barBaseGlyph), c.barW-2) + string(barCapRight) +
		strings.Repeat(" ", 2) + "0%"
	wantRule := strings.Repeat(" ", 3) + strings.Repeat(string(barBaseGlyph), c.barW)

	want := [3]string{wantMsg, wantBar, wantRule}
	if got != want {
		t.Fatalf("single/no-cursor entry mismatch:\n got  %q\n want %q", got, want)
	}
}

// TestEntryLinesMultiCursor pins the cursor gutter (border-inset, ➜/blank,
// gapW, icon — no separate left margin) and the shared bar-width contract
// (the user's bar-width contract point 2): two rows with different
// percent-text lengths ("57.2%", 5-wide, vs the shorter "10%", 3-wide)
// share ONE field width (the widest, 5) and ONE bar width — proving the
// bars, and therefore their right caps, land in exactly the same column
// despite the different percent-text lengths; the narrower text simply
// right-aligns within the shared field, growing ITS gap to the cap instead.
func TestEntryLinesMultiCursor(t *testing.T) {
	th := dialog.DefaultTheme()
	innerW := dialog.InnerWidth(50)
	c := computeCols(innerW, true, 5) // hasCursor=true, fieldW=5 (widest: "57.2%"): prefix=6, barW=31

	job0 := Job{Title: "Sync repo", Message: "Tick 2 of 5", Percent: 57.2, Icon: "glyph:tick"}
	job1 := Job{Title: "Warm cache", Message: "Fetching", Percent: 10.0, Icon: "glyph:tick"}

	got0 := entryLines(job0, 1, true, c, innerW, th, testResolver())
	got1 := entryLines(job1, 2, false, c, innerW, th, testResolver())

	wantMsg0 := strings.Repeat(" ", 6) + "1. Tick 2 of 5"
	wantBar0 := string(cursorGlyph) + strings.Repeat(" ", 2) +
		string(testIcon) + strings.Repeat(" ", 2) +
		strings.Repeat(string(barFillGlyph), 18) + strings.Repeat(string(barBaseGlyph), c.barW-18-1) + string(barCapRight) +
		strings.Repeat(" ", 2) + "57.2%"
	wantRule0 := strings.Repeat(" ", 6) + strings.Repeat(string(barBaseGlyph), c.barW)

	wantMsg1 := strings.Repeat(" ", 6) + "2. Fetching"
	wantBar1 := " " + strings.Repeat(" ", 2) +
		string(testIcon) + strings.Repeat(" ", 2) +
		strings.Repeat(string(barFillGlyph), 3) + strings.Repeat(string(barBaseGlyph), c.barW-3-1) + string(barCapRight) +
		strings.Repeat(" ", 2) + "  10%" // right-aligned in the 5-wide shared field
	wantRule1 := strings.Repeat(" ", 6) + strings.Repeat(string(barBaseGlyph), c.barW)

	if s := strip(got0[0]); s != wantMsg0 {
		t.Errorf("job0 msg row:\n got  %q\n want %q", s, wantMsg0)
	}
	if s := strip(got0[1]); s != wantBar0 {
		t.Errorf("job0 bar row (cursor visible):\n got  %q\n want %q", s, wantBar0)
	}
	if s := strip(got0[2]); s != wantRule0 {
		t.Errorf("job0 rule row:\n got  %q\n want %q", s, wantRule0)
	}
	if s := strip(got1[0]); s != wantMsg1 {
		t.Errorf("job1 msg row:\n got  %q\n want %q", s, wantMsg1)
	}
	if s := strip(got1[1]); s != wantBar1 {
		t.Errorf("job1 bar row (cursor blank):\n got  %q\n want %q", s, wantBar1)
	}
	if s := strip(got1[2]); s != wantRule1 {
		t.Errorf("job1 rule row:\n got  %q\n want %q", s, wantRule1)
	}

	// Cap-column alignment (explicit, beyond the golden pin below): both
	// rows' right cap must land at the exact same DISPLAY column,
	// prefixW+barW in (byte/rune offset would be wrong here — the cursor
	// glyph and the blank it stands in for are different byte lengths).
	if capCol0, capCol1 := capColumn(strip(got0[1])), capColumn(strip(got1[1])); capCol0 != capCol1 {
		t.Fatalf("right caps not column-aligned: job0 at %d, job1 at %d", capCol0, capCol1)
	}
}

func TestEntryLinesOverflowWindow(t *testing.T) {
	th := dialog.DefaultTheme()
	innerW := dialog.InnerWidth(50)
	c := computeCols(innerW, true, 3) // fieldW=3: "20%"/"30%" both 3-wide

	jobB := Job{Title: "Job B", Message: "msg b", Percent: 20.0, Icon: "glyph:tick"}
	jobC := Job{Title: "Job C", Message: "msg c", Percent: 30.0, Icon: "glyph:tick"}

	gotB := entryLines(jobB, 2, false, c, innerW, th, testResolver())
	gotC := entryLines(jobC, 3, true, c, innerW, th, testResolver())

	wantBarB := " " + strings.Repeat(" ", 2) +
		string(testIcon) + strings.Repeat(" ", 2) +
		strings.Repeat(string(barFillGlyph), 7) + strings.Repeat(string(barBaseGlyph), c.barW-7-1) + string(barCapRight) +
		strings.Repeat(" ", 2) + "20%"
	wantBarC := string(cursorGlyph) + strings.Repeat(" ", 2) +
		string(testIcon) + strings.Repeat(" ", 2) +
		strings.Repeat(string(barFillGlyph), 10) + strings.Repeat(string(barBaseGlyph), c.barW-10-1) + string(barCapRight) +
		strings.Repeat(" ", 2) + "30%"

	if s := strip(gotB[1]); s != wantBarB {
		t.Errorf("overflow window jobB bar row:\n got  %q\n want %q", s, wantBarB)
	}
	if s := strip(gotC[1]); s != wantBarC {
		t.Errorf("overflow window jobC (highlighted) bar row:\n got  %q\n want %q", s, wantBarC)
	}
}

// --- windowBounds: transcribed choose logic, over job count -----------------

func TestWindowBounds(t *testing.T) {
	tests := []struct {
		name                     string
		total, cursor, maxVis    int
		wantStart, wantEnd       int
		wantShowUp, wantShowDown bool
	}{
		{"fits entirely: no scroll", 2, 0, 2, 0, 2, false, false},
		{"fits entirely: single item", 1, 0, 2, 0, 1, false, false},
		{"cursor at start: down only", 4, 0, 2, 0, 2, false, true},
		{"cursor at start+1: down only", 4, 1, 2, 0, 2, false, true},
		{"cursor in middle: both indicators", 4, 2, 2, 1, 3, true, true},
		{"cursor at end: up only", 4, 3, 2, 2, 4, true, false},
		{"empty list", 0, 0, 2, 0, 0, false, false},
		// maxVis=3: jobs' real maxVisible (I1).
		{"maxVis=3: fits entirely, no scroll", 3, 1, 3, 0, 3, false, false},
		{"maxVis=3: cursor at start: down only", 5, 0, 3, 0, 3, false, true},
		{"maxVis=3: cursor centered: both indicators", 5, 2, 3, 1, 4, true, true},
		{"maxVis=3: cursor at end: up only", 5, 4, 3, 2, 5, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start, end, up, down := windowBounds(tt.total, tt.cursor, tt.maxVis)
			if start != tt.wantStart || end != tt.wantEnd || up != tt.wantShowUp || down != tt.wantShowDown {
				t.Errorf("windowBounds(%d,%d,%d) = (%d,%d,%v,%v), want (%d,%d,%v,%v)",
					tt.total, tt.cursor, tt.maxVis, start, end, up, down,
					tt.wantStart, tt.wantEnd, tt.wantShowUp, tt.wantShowDown)
			}
		})
	}
}

// --- footer: the KeyHint status line, pinned exactly (the user's layout
// contract): cancel · logs · dismiss · navigate — special-meaning hints
// first — with the I3 width-safe degrade order REVERSED from the prior
// contract: drop navigate first, then dismiss; cancel and logs never drop.
// ----------------------------------------------------------------------------

var (
	footerDismiss  = string(hintDismiss) + " dismiss"
	footerCancel   = string(hintCtrl) + " C cancel"
	footerLogs     = string(hintEnter) + " logs"
	footerNavigate = "↑↓/jk navigate"
)

func TestFooter(t *testing.T) {
	th := dialog.DefaultTheme()

	tests := []struct {
		name      string
		hasCursor bool
		innerW    int
		want      string
	}{
		{
			name:      "no cursor, plenty of room: full footer",
			hasCursor: false, innerW: 51, // width=57's innerW
			want: footerCancel + " · " + footerLogs + " · " + footerDismiss,
		},
		{
			name:      "no cursor, exact fit (31 cells): full footer",
			hasCursor: false, innerW: 31,
			want: footerCancel + " · " + footerLogs + " · " + footerDismiss,
		},
		{
			name:      "no cursor, too narrow for dismiss: drops dismiss (cancel/logs never drop)",
			hasCursor: false, innerW: 25,
			want: footerCancel + " · " + footerLogs,
		},
		{
			name:      "no cursor, below the cancel+logs floor: still just cancel+logs (cannot narrow further)",
			hasCursor: false, innerW: 15,
			want: footerCancel + " · " + footerLogs,
		},
		{
			name:      "cursor, plenty of room (width=57's innerW=51): full footer",
			hasCursor: true, innerW: 51,
			want: footerCancel + " · " + footerLogs + " · " + footerDismiss + " · " + footerNavigate,
		},
		{
			name:      "cursor, old width=50's innerW=44: drops navigate only",
			hasCursor: true, innerW: 44,
			want: footerCancel + " · " + footerLogs + " · " + footerDismiss,
		},
		{
			name:      "cursor, exact fit (31 cells) after dropping navigate",
			hasCursor: true, innerW: 31,
			want: footerCancel + " · " + footerLogs + " · " + footerDismiss,
		},
		{
			name:      "cursor, too narrow for dismiss too: drops both navigate and dismiss",
			hasCursor: true, innerW: 30,
			want: footerCancel + " · " + footerLogs,
		},
		{
			name:      "cursor, below the cancel+logs floor: still just cancel+logs (cannot narrow further)",
			hasCursor: true, innerW: 15,
			want: footerCancel + " · " + footerLogs,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := strip(footer(th, tt.hasCursor, true, tt.innerW))
			if got != tt.want {
				t.Errorf("footer(hasCursor=%v, innerW=%d):\n got  %q\n want %q", tt.hasCursor, tt.innerW, got, tt.want)
			}
		})
	}
}

// TestFooterEmptyStateIsDismissOnly: withActions=false (the persistent
// empty state, spec §6 rev) never offers cancel/logs, hasCursor or not, and
// regardless of width — there is no selected job to act on.
func TestFooterEmptyStateIsDismissOnly(t *testing.T) {
	th := dialog.DefaultTheme()
	for _, innerW := range []int{15, 31, 51} {
		got := strip(footer(th, false, false, innerW))
		if got != footerDismiss {
			t.Errorf("footer(withActions=false, innerW=%d) = %q, want dismiss-only %q", innerW, got, footerDismiss)
		}
	}
}

// --- Render: FULL-FRAME golden strings for the three approved mock
// scenarios, at the new default width (57, dialog.FloatWidthDefault), with
// the map-fake resolver. These ARE the render contract: byte-for-byte
// (post-ANSI-strip) pins of the entire bordered frame, not just
// containment checks — they demonstrate the I1 3-entries/17-row layout and
// the I3 width discipline (every line's display width == the requested
// width, never more) in one shot. Generated once from the (now-fixed)
// implementation and reviewed by eye against every spec §6 rule (cap
// placement per percent, cursor/navigate presence, footer glyph order and
// content, overflow glyphs, row counts) before being pinned — see the task
// report for the review notes. -----------------------------------------------

const goldenWidth = 57 // dialog.FloatWidthDefault — jobs' new default (I3)

var goldenSingle = "╭───────────────────────────────────────────────────────╮\n│                                                       │\n│  ▓▓▓ Task runner                                      │\n│  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━  │\n│                                                       │\n│     1. Sync repo                                      │\n│  \uf00c  🭽▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔🭾  0%  │\n│     ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔      │\n│                                                       │\n│  \U000f0634 C cancel · \U000f0311 logs · \U000f12b7 dismiss                      │\n╰───────────────────────────────────────────────────────╯"

var goldenMulti = "╭───────────────────────────────────────────────────────╮\n│                                                       │\n│  ▓▓▓ Task runner                                      │\n│  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━  │\n│                                                       │\n│        1. Tick 2 of 5                                 │\n│  ➜  \uf00c  ██████████████████████▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔🭾  57.2%  │\n│        ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔         │\n│        2. Fetching                                    │\n│     \uf00c  ████▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔🭾    10%  │\n│        ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔         │\n│                                                       │\n│  \U000f0634 C cancel · \U000f0311 logs · \U000f12b7 dismiss · ↑↓/jk navigate     │\n╰───────────────────────────────────────────────────────╯"

var goldenOverflow = "╭───────────────────────────────────────────────────────╮\n│                                                       │\n│  ▓▓▓ Task runner                                      │\n│  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━  │\n│                           \U0010f077                           │\n│        2. msg b                                       │\n│     \uf00c  ████████▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔🭾  20%  │\n│        ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔       │\n│        3. msg c                                       │\n│  ➜  \uf00c  ████████████▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔🭾  30%  │\n│        ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔       │\n│        4. msg d                                       │\n│     \uf00c  ████████████████▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔🭾  40%  │\n│        ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔       │\n│                           \U0010f078                           │\n│  \U000f0634 C cancel · \U000f0311 logs · \U000f12b7 dismiss · ↑↓/jk navigate     │\n╰───────────────────────────────────────────────────────╯"

// goldenEmpty is the persistent empty state (spec §6 rev): the frame stays
// up with a single centered muted "No task running" line and a dismiss-only
// footer — no auto-close, no `empty` wire action.
var goldenEmpty = "╭───────────────────────────────────────────────────────╮\n│                                                       │\n│  ▓▓▓ Task runner                                      │\n│  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━  │\n│                    No task running                    │\n│  \U000f12b7 dismiss                                            │\n╰───────────────────────────────────────────────────────╯"

// goldenFramelessSingle pins the --no-frame render of the exact same job as
// goldenSingle: no border rows/columns (no "╭│╰" chrome at all — the host's
// pane border is the frame), but the ▓▓▓ title block, rule, entry, and
// footer are otherwise unchanged, and the total width is still exactly
// goldenWidth (57) — --no-frame doesn't subtract 2 for a border that no
// longer exists, so the bar is 2 columns wider than goldenSingle's to fill
// the reclaimed space (the frameless width-semantics contract).
var goldenFramelessSingle = "                                                         \n  ▓▓▓ Task runner                                        \n  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━  \n                                                         \n     1. Sync repo                                        \n  \uf00c  🭽▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔🭾  0%  \n     ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔      \n                                                         \n  \U000f0634 C cancel · \U000f0311 logs · \U000f12b7 dismiss                        "

// goldenFramelessOverflowFill15 pins the pane host's production geometry
// end to end: --no-frame at width 57 with --fill-height 15 and the overflow
// worst case (5 jobs, cursor centered — both chevrons showing). 15 rows is
// exactly snug here (chrome 4 + top slot 1 + 9 entry rows + bottom slot 1):
// no padding is inserted, the down chevron sits DIRECTLY under the last
// entry's bar bottom border, and the footer is the pane's last line — the
// user-approved fixed-pane layout (job.zsh: h=15).
var goldenFramelessOverflowFill15 = "                                                         \n  ▓▓▓ Task runner                                        \n  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━  \n                            \U0010f077                            \n        2. msg b                                         \n     \uf00c  ████████▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔🭾  20%  \n        ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔       \n        3. msg c                                         \n  ➜  \uf00c  █████████████▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔🭾  30%  \n        ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔       \n        4. msg d                                         \n     \uf00c  █████████████████▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔🭾  40%  \n        ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔       \n                            \U0010f078                            \n  \U000f0634 C cancel · \U000f0311 logs · \U000f12b7 dismiss · ↑↓/jk navigate       "

// goldenFramelessEmptyFill15 pins the empty state under the same production
// geometry: the "No task running" line right under the rule, the fill
// padding below it, and the dismiss-only footer pinned to the pane's last
// line — 15 rows exactly, so summoning with nothing running still fills the
// fixed pane instead of leaving the footer mid-pane.
var goldenFramelessEmptyFill15 = "                                                         \n  ▓▓▓ Task runner                                        \n  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━  \n                     No task running                     \n                                                         \n                                                         \n                                                         \n                                                         \n                                                         \n                                                         \n                                                         \n                                                         \n                                                         \n                                                         \n  \U000f12b7 dismiss                                              "

// capColumn returns the display column (not byte offset) of a bar row's cap
// glyph — barCapRight, or barCapLeft for a 0%/indeterminate row that has no
// right cap — the column every bar in a shared-width frame must agree on
// (the user's bar-width contract point 2, cap-column alignment).
func capColumn(row string) int {
	idx := strings.IndexRune(row, barCapRight)
	if idx < 0 {
		idx = strings.IndexRune(row, barCapLeft)
	}
	if idx < 0 {
		return -1
	}
	return displaywidth.String(row[:idx])
}

// barCapColumns returns the display column of every bar row's cap glyph
// (right cap, or left cap for a 0%/indeterminate row) across a full-frame
// render — one entry per rendered job. Used to assert the user's bar-width
// contract point 2 at the whole-frame level: every bar in the frame shares
// one width, so every cap lands in the same column.
func barCapColumns(plain string) []int {
	var cols []int
	for _, line := range strings.Split(plain, "\n") {
		if col := capColumn(line); col >= 0 {
			cols = append(cols, col)
		}
	}
	return cols
}

// assertCapColumnsAligned fails unless every bar row's cap glyph lands in
// the same display column (the shared-width contract).
func assertCapColumnsAligned(t *testing.T, plain string) {
	t.Helper()
	cols := barCapColumns(plain)
	if len(cols) < 2 {
		t.Fatalf("expected >=2 bar rows to compare, found %d", len(cols))
	}
	for _, c := range cols[1:] {
		if c != cols[0] {
			t.Fatalf("bar caps not column-aligned across the frame: %v", cols)
		}
	}
}

// percentBorderGap is the frame's own right-hand content padding (dialog's
// unexported frameHPad, mirrored here — both are 2) — the fixed distance
// the user's percent-right-anchor rule (ADJUSTMENT, softening the old
// exactly-2 cap-gap rule) pins every percent row's text to, measured from
// the frame's right border.
const percentBorderGap = 2

// isBarPercentRow reports whether line is a job entry's row 2 (cursor ·
// icon · bar · percent) — the gauge apparatus (a cap or a fill/baseline
// glyph) PLUS percent text (a literal "%" or the indeterminate glyph) —
// as opposed to row 3 (the bare under-rule, gauge glyphs but no percent
// text) or any other row.
func isBarPercentRow(line string) bool {
	hasGauge := strings.ContainsRune(line, barBaseGlyph) || strings.ContainsRune(line, barFillGlyph) ||
		strings.ContainsRune(line, barCapLeft) || strings.ContainsRune(line, barCapRight)
	if !hasGauge {
		return false
	}
	return strings.ContainsRune(line, '%') || strings.Contains(line, indeterminatePercent)
}

// percentTrailingGap returns the number of blank display columns between a
// row's last non-space content and the frame's right border character
// ('│'); -1 if the row has no border (not a framed content row).
func percentTrailingGap(row string) int {
	idx := strings.LastIndex(row, "│")
	if idx < 0 {
		return -1
	}
	content := row[:idx]
	trimmed := strings.TrimRight(content, " ")
	return displaywidth.String(content) - displaywidth.String(trimmed)
}

// assertPercentRightEdgesAligned fails unless every row 2 (bar+percent) in
// plain has its percent text's right edge sitting exactly percentBorderGap
// columns from the frame's right border — the user's percent-right-anchor
// rule, which must hold regardless of the bar's ratcheted/shared width (the
// gap that flexes is the one BEFORE the text, between it and the shared cap
// column — never the one after it, to the border).
func assertPercentRightEdgesAligned(t *testing.T, plain string) {
	t.Helper()
	found := 0
	for _, line := range strings.Split(plain, "\n") {
		if !isBarPercentRow(line) {
			continue
		}
		if gap := percentTrailingGap(line); gap != percentBorderGap {
			t.Errorf("percent right-edge gap = %d, want %d (row: %q)", gap, percentBorderGap, line)
		}
		found++
	}
	if found == 0 {
		t.Fatal("expected >=1 bar+percent row to compare, found 0")
	}
}

// rowWidths returns each line's display width (post-ANSI-strip).
func rowWidths(plain string) []int {
	lines := strings.Split(plain, "\n")
	widths := make([]int, len(lines))
	for i, l := range lines {
		widths[i] = displaywidth.String(l)
	}
	return widths
}

// assertNoRowExceeds fails if any rendered row's display width exceeds want
// (I3: no row may overflow the requested --width).
func assertNoRowExceeds(t *testing.T, plain string, want int) {
	t.Helper()
	for i, w := range rowWidths(plain) {
		if w > want {
			t.Errorf("row %d width=%d exceeds requested width=%d: %q", i, w, want, strings.Split(plain, "\n")[i])
		}
	}
}

func TestRenderSingleJobNoCursor(t *testing.T) {
	th := dialog.DefaultTheme()
	jobsList := []Job{{ID: "a", Title: "Sync repo", Percent: 0.0, Icon: "glyph:tick"}}
	plain := strip(Render(jobsList, 0, goldenWidth, th, testResolver(), 0, false, 0))

	if plain != goldenSingle {
		t.Fatalf("single/no-cursor golden mismatch:\n got:\n%s\n\nwant:\n%s", plain, goldenSingle)
	}
	if n := strings.Count(plain, "\n") + 1; n != 11 {
		t.Errorf("rendered height = %d, want 11 (chrome 6 + the always-reserved top slot + 3 entry rows + the blank bottom slot)", n)
	}
	assertNoRowExceeds(t, plain, goldenWidth)
}

// TestRenderFramelessSingleJobGolden pins --no-frame's exact byte output for
// the same job/width as TestRenderSingleJobNoCursor: no "╭│╰" border chrome
// at all, height 2 shorter (no top/bottom border rows), every row still
// exactly goldenWidth columns wide (edge-to-edge Mantle fill takes over the
// 2 columns the border used to occupy — the frameless width-semantics
// contract: --width is the total content width, no −2 for borders).
func TestRenderFramelessSingleJobGolden(t *testing.T) {
	th := dialog.DefaultTheme()
	jobsList := []Job{{ID: "a", Title: "Sync repo", Percent: 0.0, Icon: "glyph:tick"}}
	plain := strip(Render(jobsList, 0, goldenWidth, th, testResolver(), 0, true, 0))

	if plain != goldenFramelessSingle {
		t.Fatalf("frameless single/no-cursor golden mismatch:\n got:\n%s\n\nwant:\n%s", plain, goldenFramelessSingle)
	}
	if n := strings.Count(plain, "\n") + 1; n != 9 {
		t.Errorf("frameless rendered height = %d, want 9 (the framed golden's 11, minus the 2 border rows)", n)
	}
	for _, bad := range []string{"╭", "╮", "╰", "╯", "│"} {
		if strings.Contains(plain, bad) {
			t.Errorf("frameless render must carry no border glyphs, found %q", bad)
		}
	}
	assertNoRowExceeds(t, plain, goldenWidth)
	for i, w := range rowWidths(plain) {
		if w != goldenWidth {
			t.Errorf("frameless row %d width=%d, want exactly %d (edge-to-edge background fill)", i, w, goldenWidth)
		}
	}
}

// TestRenderFramelessFramedByteIdentical pins the "no regression to framed
// mode" half of the --no-frame contract directly: framed calls (frameless=
// false) are unaffected by the new parameter — same bytes as the pre-
// --no-frame implementation, across every approved mock scenario the goldens
// above already pin (this test asserts the parameter plumbing itself didn't
// silently change framed behavior, on top of those unchanged goldens still
// passing verbatim).
func TestRenderFramelessFramedByteIdentical(t *testing.T) {
	th := dialog.DefaultTheme()
	single := []Job{{ID: "a", Title: "Sync repo", Percent: 0.0, Icon: "glyph:tick"}}
	multi := []Job{
		{ID: "a", Title: "Sync repo", Message: "Tick 2 of 5", Percent: 57.2, Icon: "glyph:tick"},
		{ID: "b", Title: "Warm cache", Message: "Fetching", Percent: 10.0, Icon: "glyph:tick"},
	}
	if got := strip(Render(single, 0, goldenWidth, th, testResolver(), 0, false, 0)); got != goldenSingle {
		t.Errorf("framed single render changed:\n got:\n%s\n\nwant:\n%s", got, goldenSingle)
	}
	if got := strip(Render(multi, 0, goldenWidth, th, testResolver(), 0, false, 0)); got != goldenMulti {
		t.Errorf("framed multi render changed:\n got:\n%s\n\nwant:\n%s", got, goldenMulti)
	}
	if got := strip(Render(nil, 0, goldenWidth, th, testResolver(), 0, false, 0)); got != goldenEmpty {
		t.Errorf("framed empty-state render changed:\n got:\n%s\n\nwant:\n%s", got, goldenEmpty)
	}
}

// TestNaturalBarWidthFramelessWidensBar: the frameless seam
// (innerWidth/InnerWidthFrameless) must actually be reached by
// NaturalBarWidth — the model's ratchet input has to agree with what Render
// will do, or the shrink-only ratchet would clamp against the wrong
// geometry (2 columns narrower than frameless actually renders).
func TestNaturalBarWidthFramelessWidensBar(t *testing.T) {
	jobsList := []Job{{ID: "a", Title: "Sync repo", Percent: 0.0, Icon: "glyph:tick"}}
	framed := NaturalBarWidth(jobsList, 0, goldenWidth, false)
	frameless := NaturalBarWidth(jobsList, 0, goldenWidth, true)
	if want := framed + 2; frameless != want {
		t.Errorf("NaturalBarWidth(frameless=true) = %d, want %d (framed %d + the 2 border columns reclaimed)", frameless, want, framed)
	}
}

// TestRenderEmptyState (spec §6 rev): a nil/empty job list renders the
// persistent empty state — a single centered muted "No task running" line
// and a dismiss-only footer, no cursor, no cancel/logs hints — instead of
// the retired ~1s completed beat.
func TestRenderEmptyState(t *testing.T) {
	th := dialog.DefaultTheme()
	plain := strip(Render(nil, 0, goldenWidth, th, testResolver(), 0, false, 0))

	if plain != goldenEmpty {
		t.Fatalf("empty-state golden mismatch:\n got:\n%s\n\nwant:\n%s", plain, goldenEmpty)
	}
	if n := strings.Count(plain, "\n") + 1; n != 7 {
		t.Errorf("rendered height = %d, want 7", n)
	}
	if strings.Contains(plain, string(hintCtrl)) || strings.Contains(plain, string(hintEnter)) {
		t.Error("empty state must not offer cancel/logs — nothing is selected")
	}
	assertNoRowExceeds(t, plain, goldenWidth)
}

func TestRenderMultiJobCursor(t *testing.T) {
	th := dialog.DefaultTheme()
	jobsList := []Job{
		{ID: "a", Title: "Sync repo", Message: "Tick 2 of 5", Percent: 57.2, Icon: "glyph:tick"},
		{ID: "b", Title: "Warm cache", Message: "Fetching", Percent: 10.0, Icon: "glyph:tick"},
	}
	plain := strip(Render(jobsList, 0, goldenWidth, th, testResolver(), 0, false, 0))

	if plain != goldenMulti {
		t.Fatalf("multi/cursor golden mismatch:\n got:\n%s\n\nwant:\n%s", plain, goldenMulti)
	}
	if n := strings.Count(plain, "\n") + 1; n != 14 {
		t.Errorf("rendered height = %d, want 14 (chrome 6 + top slot + 6 entry rows + the blank bottom slot)", n)
	}
	if strings.Contains(plain, string(overflowUp)) || strings.Contains(plain, string(overflowDown)) {
		t.Error("no overflow indicators expected when every job fits (maxVisible=3, only 2 jobs)")
	}
	assertNoRowExceeds(t, plain, goldenWidth)
	// The user's bar-width contract point 2: job a's "57.2%" (5-wide) and
	// job b's "10%" (3-wide) share one bar width, so their caps land in the
	// same column despite the different percent-text lengths.
	assertCapColumnsAligned(t, plain)
	// The percent-right-anchor rule: both rows' percent text right edges
	// land at the same fixed border gap despite the different text widths.
	assertPercentRightEdgesAligned(t, plain)
}

func TestRenderOverflowBothIndicators(t *testing.T) {
	th := dialog.DefaultTheme()
	jobsList := []Job{
		{ID: "a", Title: "Job A", Message: "msg a", Percent: 10.0, Icon: "glyph:tick"},
		{ID: "b", Title: "Job B", Message: "msg b", Percent: 20.0, Icon: "glyph:tick"},
		{ID: "c", Title: "Job C", Message: "msg c", Percent: 30.0, Icon: "glyph:tick"},
		{ID: "d", Title: "Job D", Message: "msg d", Percent: 40.0, Icon: "glyph:tick"},
		{ID: "e", Title: "Job E", Message: "msg e", Percent: 50.0, Icon: "glyph:tick"},
	}
	// 5 jobs, maxVisible=3 (I1): cursor=2 centers the window on job C
	// (indices 1..3 = b, c, d), leaving jobs both above (a) and below (e)
	// the visible window — both overflow indicators must show, and the
	// window shows exactly 3 entries (I1's spec-mandated count).
	plain := strip(Render(jobsList, 2, goldenWidth, th, testResolver(), 0, false, 0))

	if plain != goldenOverflow {
		t.Fatalf("overflow/both-indicators golden mismatch:\n got:\n%s\n\nwant:\n%s", plain, goldenOverflow)
	}
	if n := strings.Count(plain, "\n") + 1; n != 17 {
		t.Errorf("rendered height = %d, want exactly 17 (the framed worst-case ceiling; the down chevron occupies the bottom slot, directly before the footer)", n)
	}
	if strings.Contains(plain, "msg a") || strings.Contains(plain, "msg e") {
		t.Error("jobs outside the 3-entry window must not render")
	}
	assertNoRowExceeds(t, plain, goldenWidth)
	assertCapColumnsAligned(t, plain)
	assertPercentRightEdgesAligned(t, plain)
}

// TestRenderBarWidthClamp pins Render's barWidth parameter directly (the
// user's bar-width contract point 4): Render stays a pure function of its
// arguments, including the caller-resolved ratchet — it does not compute
// or persist any ratchet of its own, only clamps c.barW down to barWidth
// when barWidth is positive and smaller than this render's natural width.
// It also pins the percent-right-anchor rule under that same clamp (the
// ADJUSTMENT): a clamped barW shortens the row's own content well short of
// innerW, but the percent text's right edge must still land at the fixed
// percentBorderGap from the border — the lead-in gap before the text
// absorbs the clamp instead of stranding it as unstyled trailing pad past
// the text.
func TestRenderBarWidthClamp(t *testing.T) {
	th := dialog.DefaultTheme()
	jobsList := []Job{
		{ID: "a", Title: "Sync repo", Percent: 57.2, Icon: "glyph:tick"},
		{ID: "b", Title: "Warm cache", Percent: 10.0, Icon: "glyph:tick"},
	}
	natural := NaturalBarWidth(jobsList, 0, goldenWidth, false)

	// barWidth=0: no clamp, renders at the natural width.
	plain0 := strip(Render(jobsList, 0, goldenWidth, th, testResolver(), 0, false, 0))

	// A ratchet smaller than natural must narrow the rendered bars.
	clamp := natural - 5
	plainClamped := strip(Render(jobsList, 0, goldenWidth, th, testResolver(), clamp, false, 0))
	capsClamped := barCapColumns(plainClamped)
	capsNatural := barCapColumns(plain0)
	if len(capsClamped) != 2 || len(capsNatural) != 2 {
		t.Fatalf("expected 2 bar rows in each render, got natural=%v clamped=%v", capsNatural, capsClamped)
	}
	if capsClamped[0] != capsNatural[0]-5 {
		t.Errorf("clamped cap column = %d, want %d (natural - 5)", capsClamped[0], capsNatural[0]-5)
	}
	assertCapColumnsAligned(t, plainClamped)
	// The regression: BEFORE the percent-right-anchor fix, clamping barW
	// shrank the row's own content short of innerW and nothing repositioned
	// the percent field, so its right edge drifted away from the border by
	// the clamp amount instead of staying fixed. Must hold for both the
	// natural (unclamped) and clamped renders, across the two different
	// percent-text widths ("57.2%" vs "10%") in this frame.
	assertPercentRightEdgesAligned(t, plain0)
	assertPercentRightEdgesAligned(t, plainClamped)

	// A ratchet LARGER than natural must have no effect (Render only ever
	// narrows, it never widens past the natural geometry).
	plainWide := strip(Render(jobsList, 0, goldenWidth, th, testResolver(), natural+10, false, 0))
	if plainWide != plain0 {
		t.Error("a ratchet wider than natural must not change the render")
	}
}

// TestFooterWidthStress (I3 covering evidence): across a realistic width
// range (>=30 — below that even the non-droppable navigate+dismiss floor
// can exceed innerW, an inherent floor given "dismiss never drops", not a
// bug) and every scenario's job count/cursor position, no rendered row's
// display width may exceed the requested --width. This is the case that
// used to fail at the OLD default (width=50: the >=2-job footer's 45 cells
// exceeded InnerWidth(50)=44, so lipgloss stretched the frame to 51 cols).
func TestFooterWidthStress(t *testing.T) {
	th := dialog.DefaultTheme()
	single := []Job{{ID: "a", Title: "Sync repo", Percent: 0.0, Icon: "glyph:tick"}}
	multi := []Job{
		{ID: "a", Title: "Sync repo", Message: "Tick 2 of 5", Percent: 57.2, Icon: "glyph:tick"},
		{ID: "b", Title: "Warm cache", Message: "Fetching", Percent: 10.0, Icon: "glyph:tick"},
	}
	var overflow []Job
	for i := 0; i < 5; i++ {
		overflow = append(overflow, Job{ID: fmt.Sprintf("j%d", i), Title: fmt.Sprintf("Job %d", i), Percent: float64(i * 10)})
	}

	widths := []int{30, 35, 40, 44, 50, 57, 64, 80, 100}
	scenarios := []struct {
		name    string
		jobs    []Job
		cursors []int
	}{
		{"single", single, []int{0}},
		{"multi", multi, []int{0, 1}},
		{"overflow", overflow, []int{0, 1, 2, 3, 4}},
	}
	for _, sc := range scenarios {
		for _, w := range widths {
			for _, cursor := range sc.cursors {
				t.Run(fmt.Sprintf("%s/width=%d/cursor=%d", sc.name, w, cursor), func(t *testing.T) {
					plain := strip(Render(sc.jobs, cursor, w, th, testResolver(), 0, false, 0))
					assertNoRowExceeds(t, plain, w)
				})
			}
		}
	}
}

// --- fillHeight: the fixed-pane footer-pinning contract (the pane host
// runs a FIXED 15-row float with live resize suspended; --fill-height pads
// blank background rows above the footer so the hint row lands on the
// pane's last line instead of hugging the content). -------------------------

// TestRenderFillHeightPadsToExactHeight: with fillHeight set, every state
// renders EXACTLY that many rows, the footer is the last row, and rows
// never exceed the requested width. fillHeight only ever pads — a render
// naturally taller than fillHeight is left alone (no truncation).
func TestRenderFillHeightPadsToExactHeight(t *testing.T) {
	th := dialog.DefaultTheme()
	single := []Job{{ID: "a", Title: "Sync repo", Percent: 0.0, Icon: "glyph:tick"}}
	var overflow []Job
	for i := 0; i < 5; i++ {
		overflow = append(overflow, Job{ID: fmt.Sprintf("j%d", i), Title: fmt.Sprintf("Job %d", i), Message: fmt.Sprintf("msg %d", i), Percent: float64(10 * (i + 1)), Icon: "glyph:tick"})
	}
	scenarios := []struct {
		name string
		jobs []Job
	}{
		{"empty", nil},
		{"single", single},
		{"overflow", overflow},
	}
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			plain := strip(Render(sc.jobs, 0, goldenWidth, th, testResolver(), 0, true, 15))
			lines := strings.Split(plain, "\n")
			if len(lines) != 15 {
				t.Fatalf("height = %d, want exactly 15", len(lines))
			}
			if last := lines[len(lines)-1]; !strings.Contains(last, string(hintDismiss)) {
				t.Errorf("footer must be the LAST row (pinned to the pane bottom), got %q", last)
			}
			assertNoRowExceeds(t, plain, goldenWidth)
		})
	}

	// Padding-only: a fillHeight below the natural height changes nothing.
	natural := strip(Render(single, 0, goldenWidth, th, testResolver(), 0, true, 0))
	if got := strip(Render(single, 0, goldenWidth, th, testResolver(), 0, true, 5)); got != natural {
		t.Error("fillHeight below the natural height must not shrink or alter the render")
	}
	// fillHeight=0 is "off": byte-identical to the pre-fill render.
	if got := strip(Render(single, 0, goldenWidth, th, testResolver(), 0, true, 0)); got != natural {
		t.Error("fillHeight=0 must be a no-op")
	}
}

// TestRenderFillHeightProductionGoldens pins the two byte-exact renders the
// pane host actually ships (--no-frame --width 57 --fill-height 15): the
// snug overflow worst case (down chevron directly under the last entry's
// bar bottom border — the user's "no empty line" sign-off) and the padded
// empty state.
func TestRenderFillHeightProductionGoldens(t *testing.T) {
	th := dialog.DefaultTheme()
	var overflow []Job
	for i, id := range []string{"a", "b", "c", "d", "e"} {
		overflow = append(overflow, Job{ID: id, Title: "Job " + strings.ToUpper(id), Message: "msg " + id, Percent: float64(10 * (i + 1)), Icon: "glyph:tick"})
	}
	if got := strip(Render(overflow, 2, goldenWidth, th, testResolver(), 0, true, 15)); got != goldenFramelessOverflowFill15 {
		t.Errorf("frameless overflow fill-15 golden mismatch:\n got:\n%s\n\nwant:\n%s", got, goldenFramelessOverflowFill15)
	}
	if got := strip(Render(nil, 0, goldenWidth, th, testResolver(), 0, true, 15)); got != goldenFramelessEmptyFill15 {
		t.Errorf("frameless empty fill-15 golden mismatch:\n got:\n%s\n\nwant:\n%s", got, goldenFramelessEmptyFill15)
	}
}

// TestRenderLayoutStability pins the two anti-jump rules the fixed pane
// depends on (both born from live defects):
//
//  1. Entries always start at the same row — the top indicator slot is an
//     unconditional row (blank without hidden-above entries), so neither
//     the up chevron appearing nor the task count crossing into overflow
//     shifts the entries ("make the tasks always render one line down").
//  2. For a fixed job list, the render height never depends on the cursor —
//     a height that did made the pane-host resize hook flap per keystroke
//     and corrupted the tmux window's manual size.
func TestRenderLayoutStability(t *testing.T) {
	th := dialog.DefaultTheme()
	firstEntryRow := func(plain string) int {
		for i, l := range strings.Split(plain, "\n") {
			if strings.Contains(l, ". ") { // the "N. " index prefix
				return i
			}
		}
		return -1
	}
	// Rule 1: 1, 2 (cursor appears), 3 (window full), 5 (overflow) jobs —
	// the first entry's msg row must sit on the same row in every render.
	var want int
	for _, n := range []int{1, 2, 3, 5} {
		var jobsList []Job
		for i := 0; i < n; i++ {
			jobsList = append(jobsList, Job{ID: fmt.Sprintf("j%d", i), Title: fmt.Sprintf("Job %d", i), Percent: 50, Icon: "glyph:tick"})
		}
		plain := strip(Render(jobsList, 0, goldenWidth, th, testResolver(), 0, false, 0))
		row := firstEntryRow(plain)
		if row < 0 {
			t.Fatalf("n=%d: no entry row found", n)
		}
		if n == 1 {
			want = row
		} else if row != want {
			t.Errorf("n=%d: first entry at row %d, want %d (entries must never shift)", n, row, want)
		}
	}
	// Rule 2: height is cursor-independent, with and without fillHeight.
	var jobsList []Job
	for i := 0; i < 6; i++ {
		jobsList = append(jobsList, Job{ID: fmt.Sprintf("j%d", i), Title: fmt.Sprintf("Job %d", i), Percent: float64(i * 10), Icon: "glyph:tick"})
	}
	for _, fill := range []int{0, 15} {
		heights := map[int]bool{}
		for cursor := 0; cursor < len(jobsList); cursor++ {
			plain := strip(Render(jobsList, cursor, goldenWidth, th, testResolver(), 0, true, fill))
			heights[strings.Count(plain, "\n")+1] = true
		}
		if len(heights) != 1 {
			t.Errorf("fill=%d: render height varies with cursor position: %v", fill, heights)
		}
	}
}

// TestRenderEntryIndexIsFullListPosition: the "N. " prefix is the job's
// 1-based position in the FULL list, not in the visible window — scrolling
// keeps each task's number stable (jobs 2..4 visible => "2."/"3."/"4.").
func TestRenderEntryIndexIsFullListPosition(t *testing.T) {
	th := dialog.DefaultTheme()
	var jobsList []Job
	for i := 0; i < 5; i++ {
		jobsList = append(jobsList, Job{ID: fmt.Sprintf("j%d", i), Title: fmt.Sprintf("Job %d", i), Message: fmt.Sprintf("msg %d", i), Percent: 50, Icon: "glyph:tick"})
	}
	plain := strip(Render(jobsList, 2, goldenWidth, th, testResolver(), 0, false, 0))
	for _, want := range []string{"2. msg 1", "3. msg 2", "4. msg 3"} {
		if !strings.Contains(plain, want) {
			t.Errorf("scrolled window missing full-list index %q:\n%s", want, plain)
		}
	}
	for _, bad := range []string{"1. msg", "5. msg"} {
		if strings.Contains(plain, bad) {
			t.Errorf("out-of-window entry %q must not render", bad)
		}
	}
}

// TestRowBudget stress-tests the 17-row ceiling across job counts and cursor
// positions (including the both-indicators worst case).
func TestRowBudget(t *testing.T) {
	th := dialog.DefaultTheme()
	for n := 1; n <= 20; n++ {
		var jobsList []Job
		for i := 0; i < n; i++ {
			jobsList = append(jobsList, Job{ID: fmt.Sprintf("j%02d", i), Title: fmt.Sprintf("Job %d", i), Percent: float64(i)})
		}
		for cursor := 0; cursor < n; cursor++ {
			plain := strip(Render(jobsList, cursor, 50, th, testResolver(), 0, false, 0))
			if h := len(strings.Split(plain, "\n")); h > 17 {
				t.Fatalf("n=%d cursor=%d: height=%d, want <=17", n, cursor, h)
			}
		}
	}
}

// --- gauge color: one hue for the whole bar apparatus (F2), default green,
// live-overridable via --theme-gauge/TROUPE_THEME_GAUGE. The full-frame
// goldens above are unstyled (ANSI-stripped) by design, so the color
// contract needs its own pin, asserting on the RAW (unstripped) output. ----

// fgRGBTriplet returns the "38;2;R;G;B" SGR fragment a lipgloss Foreground
// of hex renders — as a fragment, not the full "\x1b[...m" sequence, because
// jobs' gaugeStyle also carries a Background (the Mantle bleed-guard), so
// fg+bg are combined into one SGR whose fg segment ends in ';' (continuing
// into "48;2;...") rather than 'm'; matching the raw triplet is robust to
// that combination either way.
func fgRGBTriplet(hex string) string {
	r, g, b := theme.ParseHex(hex)
	return fmt.Sprintf("38;2;%d;%d;%d", r, g, b)
}

// TestGaugeStyleDefaultsToThemeGreen: DefaultTheme's Gauge is the theme
// package's Catppuccin green constant, and that is the color the bar
// actually renders with when no override is in play.
func TestGaugeStyleDefaultsToThemeGreen(t *testing.T) {
	th := dialog.DefaultTheme()
	if th.Gauge != theme.Green {
		t.Fatalf("DefaultTheme().Gauge = %q, want theme.Green (%q)", th.Gauge, theme.Green)
	}
	raw := renderBar(57.2, 28, th)
	if want := fgRGBTriplet(theme.Green); !strings.Contains(raw, want) {
		t.Fatalf("renderBar with the default theme must paint in theme.Green (%q), raw = %q", want, raw)
	}
}

// TestGaugeStyleAppliesOverride: a live --theme-gauge/TROUPE_THEME_GAUGE
// override (a distinct hex, standing in for "compare green vs yellow live")
// reaches every part of the gauge — fill+caps (row 2's renderBar) and the
// bar's bottom edge (row 3's under-rule, entryLines) — via the one shared
// gaugeStyle, proving the plumbing from dialog.Theme.Gauge to the rendered
// ANSI actually works end to end (not just that a struct field got set).
func TestGaugeStyleAppliesOverride(t *testing.T) {
	th := dialog.DefaultTheme()
	th.Gauge = "#ffff00" // stand-in for a live green-vs-yellow comparison
	wantSGR := fgRGBTriplet("#ffff00")

	innerW := dialog.InnerWidth(50)
	c := computeCols(innerW, false, 5) // fieldW=5 ("57.2%")
	job := Job{Title: "Sync repo", Percent: 57.2, Icon: "glyph:tick"}
	lines := entryLines(job, 1, false, c, innerW, th, testResolver())

	barRow, underEdgeRow := lines[1], lines[2]
	if !strings.Contains(barRow, wantSGR) {
		t.Errorf("bar row (fill/caps) missing the override color %q: %q", wantSGR, barRow)
	}
	if !strings.Contains(underEdgeRow, wantSGR) {
		t.Errorf("under-edge row (the bar's bottom frame) missing the override color %q: %q", wantSGR, underEdgeRow)
	}
	// The default green must NOT leak through once overridden.
	if defaultSGR := fgRGBTriplet(theme.Green); strings.Contains(barRow, defaultSGR) || strings.Contains(underEdgeRow, defaultSGR) {
		t.Error("override in play but the default green SGR still appears — override didn't fully replace it")
	}
}

// TestRenderRightCapSurvivesOverflowAndClamp is the render-level regression
// matrix for the missing-cap defect: every combination of window position
// (first/middle/last visible), overflow (5 jobs against maxVisible=3), and
// shared bar width (natural vs ratchet-clamped down to barW=1, the extreme
// that provoked both the near-0% regression and its near-100% mirror) must
// still land the caps the renderBar contract promises for each entry's own
// pct — decoded straight off the real Render() output, not just renderBar
// in isolation, so any hole in the window/column plumbing would show up
// here too. jobsList mixes every boundary state in one frame:
// indeterminate, 0%, a "just started" pct that rounds DOWN to 0 filled
// cells, a "nearly done" pct that rounds UP to filled==barW under clamp,
// and true 100% — cycled across cursor positions so each state visits the
// window's first, middle, and last visible row in turn.
//
// The right-cap expectation encodes the approved contract directly: below
// 100% the right cap is always present, EXCEPT the one degenerate geometry
// where it cannot be — a no-fill bar (pct<=0, or rounded fill of 0 cells)
// at barW==1, whose single cell goes to the LEFT cap (the full frame
// collapsed to its left edge).
func TestRenderRightCapSurvivesOverflowAndClamp(t *testing.T) {
	th := dialog.DefaultTheme()
	resolver := testResolver()
	percents := []float64{-1, 0, 0.4, 99.9, 100}
	const width = 50

	for _, frameless := range []bool{false, true} {
		for _, bw := range []int{0, 1, 3} { // 0=natural; 1/3=ratchet-clamped
			for cursor := 0; cursor < len(percents); cursor++ {
				name := fmt.Sprintf("frameless=%v/barWidth=%d/cursor=%d", frameless, bw, cursor)
				t.Run(name, func(t *testing.T) {
					jobsList := make([]Job, len(percents))
					for i, p := range percents {
						jobsList[i] = Job{ID: fmt.Sprintf("j%d", i), Title: "t", Percent: p}
					}

					innerW := innerWidth(width, frameless)
					c, start, end, _, _ := resolveCols(jobsList, cursor, innerW)
					if bw > 0 && bw < c.barW {
						c.barW = bw
					}

					plain := strip(Render(jobsList, cursor, width, th, resolver, bw, frameless, 0))
					lines := strings.Split(plain, "\n")
					var barRows []string
					for _, l := range lines {
						if strings.ContainsRune(l, barFillGlyph) || strings.ContainsRune(l, barCapLeft) || strings.ContainsRune(l, barCapRight) {
							barRows = append(barRows, l)
						}
					}
					if len(barRows) != end-start {
						t.Fatalf("got %d bar rows, want %d (window [%d,%d))", len(barRows), end-start, start, end)
					}
					for row, i := 0, start; i < end; row, i = row+1, i+1 {
						pct := jobsList[i].Percent
						wantBar := strip(renderBar(pct, c.barW, th))
						if !strings.Contains(barRows[row], wantBar) {
							t.Errorf("job idx=%d pct=%v (window row %d, barW=%d): rendered row does not contain the exact renderBar output\n row:  %q\n want substring: %q",
								i, pct, row, c.barW, barRows[row], wantBar)
						}
						hasRight := strings.ContainsRune(barRows[row], barCapRight)
						filled := 0
						if pct > 0 {
							filled = int(math.Round(pct / 100 * float64(c.barW)))
						}
						noFill := pct <= 0 || filled == 0
						wantRight := pct < 100 && !(noFill && c.barW == 1)
						if hasRight != wantRight {
							t.Errorf("job idx=%d pct=%v (window row %d, barW=%d): right cap present=%v, want %v\n row: %q",
								i, pct, row, c.barW, hasRight, wantRight, barRows[row])
						}
					}
				})
			}
		}
	}
}
