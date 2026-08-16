package jobs

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/Townk/troupe/dialog"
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
		{
			name: "0% keeps the left cap, no right cap",
			pct:  0.0, barW: 10,
			want: string(barCapLeft) + strings.Repeat(string(barBaseGlyph), 9),
		},
		{
			name: "indeterminate renders like 0%",
			pct:  -1, barW: 10,
			want: string(barCapLeft) + strings.Repeat(string(barBaseGlyph), 9),
		},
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
		{
			name: "100% is solid fill, no caps",
			pct:  100.0, barW: 10,
			want: strings.Repeat(string(barFillGlyph), 10),
		},
		{
			name: "barW=1 at 0% is just the left cap",
			pct:  0.0, barW: 1,
			want: string(barCapLeft),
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

func TestFormatPercent(t *testing.T) {
	tests := []struct {
		pct  float64
		want string
	}{
		{0.0, "0.0%"},
		{57.2, "57.2%"},
		{10.0, "10.0%"},
		{100.0, "100.0%"},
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

func TestEntryLinesSingleNoCursor(t *testing.T) {
	th := dialog.DefaultTheme()
	innerW := dialog.InnerWidth(50) // 44
	c := computeCols(innerW, false) // hasCursor=false: prefix=5, barW=31

	job := Job{Title: "Sync repo", Message: "", Percent: 0.0, Icon: "glyph:tick"}
	lines := entryLines(job, false, c, innerW, th, testResolver())
	got := [3]string{strip(lines[0]), strip(lines[1]), strip(lines[2])}

	wantMsg := strings.Repeat(" ", 5) + "Sync repo"
	wantBar := strings.Repeat(" ", 2) + string(testIcon) + strings.Repeat(" ", 2) +
		string(barCapLeft) + strings.Repeat(string(barBaseGlyph), 30) +
		strings.Repeat(" ", 2) + "  0.0%"
	wantRule := strings.Repeat(" ", 5) + strings.Repeat(string(barBaseGlyph), innerW-5)

	want := [3]string{wantMsg, wantBar, wantRule}
	if got != want {
		t.Fatalf("single/no-cursor entry mismatch:\n got  %q\n want %q", got, want)
	}
}

func TestEntryLinesMultiCursor(t *testing.T) {
	th := dialog.DefaultTheme()
	innerW := dialog.InnerWidth(50)
	c := computeCols(innerW, true) // hasCursor=true: prefix=8, barW=28

	job0 := Job{Title: "Sync repo", Message: "Tick 2 of 5", Percent: 57.2, Icon: "glyph:tick"}
	job1 := Job{Title: "Warm cache", Message: "Fetching", Percent: 10.0, Icon: "glyph:tick"}

	got0 := entryLines(job0, true, c, innerW, th, testResolver())
	got1 := entryLines(job1, false, c, innerW, th, testResolver())

	wantMsg0 := strings.Repeat(" ", 8) + "Tick 2 of 5"
	wantBar0 := strings.Repeat(" ", 2) + string(cursorGlyph) + strings.Repeat(" ", 2) +
		string(testIcon) + strings.Repeat(" ", 2) +
		strings.Repeat(string(barFillGlyph), 16) + strings.Repeat(string(barBaseGlyph), 11) + string(barCapRight) +
		strings.Repeat(" ", 2) + " 57.2%"
	wantRule0 := strings.Repeat(" ", 8) + strings.Repeat(string(barBaseGlyph), innerW-8)

	wantMsg1 := strings.Repeat(" ", 8) + "Fetching"
	wantBar1 := strings.Repeat(" ", 2) + " " + strings.Repeat(" ", 2) +
		string(testIcon) + strings.Repeat(" ", 2) +
		strings.Repeat(string(barFillGlyph), 3) + strings.Repeat(string(barBaseGlyph), 24) + string(barCapRight) +
		strings.Repeat(" ", 2) + " 10.0%"
	wantRule1 := wantRule0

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
}

func TestEntryLinesOverflowWindow(t *testing.T) {
	th := dialog.DefaultTheme()
	innerW := dialog.InnerWidth(50)
	c := computeCols(innerW, true)

	jobB := Job{Title: "Job B", Message: "msg b", Percent: 20.0, Icon: "glyph:tick"}
	jobC := Job{Title: "Job C", Message: "msg c", Percent: 30.0, Icon: "glyph:tick"}

	gotB := entryLines(jobB, false, c, innerW, th, testResolver())
	gotC := entryLines(jobC, true, c, innerW, th, testResolver())

	wantBarB := strings.Repeat(" ", 2) + " " + strings.Repeat(" ", 2) +
		string(testIcon) + strings.Repeat(" ", 2) +
		strings.Repeat(string(barFillGlyph), 6) + strings.Repeat(string(barBaseGlyph), 21) + string(barCapRight) +
		strings.Repeat(" ", 2) + " 20.0%"
	wantBarC := strings.Repeat(" ", 2) + string(cursorGlyph) + strings.Repeat(" ", 2) +
		string(testIcon) + strings.Repeat(" ", 2) +
		strings.Repeat(string(barFillGlyph), 8) + strings.Repeat(string(barBaseGlyph), 19) + string(barCapRight) +
		strings.Repeat(" ", 2) + " 30.0%"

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

// --- footer: the KeyHint status line, pinned exactly (spec §6) -------------

func TestFooter(t *testing.T) {
	th := dialog.DefaultTheme()

	wantNoCursor := fmt.Sprintf("%s dismiss · %s C cancel · %s logs", string(hintDismiss), string(hintCtrl), string(hintEnter))
	if got := strip(footer(th, false)); got != wantNoCursor {
		t.Errorf("footer(hasCursor=false):\n got  %q\n want %q", got, wantNoCursor)
	}

	wantCursor := fmt.Sprintf("↑↓ navigate · %s dismiss · %s C cancel · %s logs", string(hintDismiss), string(hintCtrl), string(hintEnter))
	if got := strip(footer(th, true)); got != wantCursor {
		t.Errorf("footer(hasCursor=true):\n got  %q\n want %q", got, wantCursor)
	}
}

// --- Render: full-widget structural assertions for the three scenarios -----

func TestRenderSingleJobNoCursor(t *testing.T) {
	th := dialog.DefaultTheme()
	jobsList := []Job{{ID: "a", Title: "Sync repo", Percent: 0.0, Icon: "glyph:tick"}}
	plain := strip(Render(jobsList, 0, 50, th, testResolver()))

	if !strings.Contains(plain, "▓▓▓ "+Title) {
		t.Error("title missing")
	}
	if strings.Contains(plain, string(cursorGlyph)) {
		t.Error("cursor must not appear with a single job")
	}
	if strings.Contains(plain, "navigate") {
		t.Error("navigate hint must not appear with a single job")
	}
	if !strings.Contains(plain, string(barCapLeft)) {
		t.Error("0% bar must show the left cap")
	}
	if strings.Contains(plain, string(barCapRight)) {
		t.Error("0% bar must not show the right cap")
	}
	if !strings.Contains(plain, "Sync repo") {
		t.Error("message (fallback: title) missing")
	}
	if !strings.Contains(plain, "0.0%") {
		t.Error("percent missing")
	}
	if n := len(strings.Split(plain, "\n")); n > 17 {
		t.Errorf("rendered height = %d, want <=17", n)
	}
}

func TestRenderMultiJobCursor(t *testing.T) {
	th := dialog.DefaultTheme()
	jobsList := []Job{
		{ID: "a", Title: "Sync repo", Message: "Tick 2 of 5", Percent: 57.2, Icon: "glyph:tick"},
		{ID: "b", Title: "Warm cache", Message: "Fetching", Percent: 10.0, Icon: "glyph:tick"},
	}
	plain := strip(Render(jobsList, 0, 50, th, testResolver()))

	if !strings.Contains(plain, string(cursorGlyph)) {
		t.Error("cursor must appear with >=2 jobs")
	}
	if !strings.Contains(plain, "↑↓ navigate") {
		t.Error("navigate hint must appear with >=2 jobs")
	}
	if !strings.Contains(plain, "57.2%") || !strings.Contains(plain, "10.0%") {
		t.Error("both job percentages must render")
	}
	if !strings.Contains(plain, "Tick 2 of 5") || !strings.Contains(plain, "Fetching") {
		t.Error("both job messages must render")
	}
	if strings.Contains(plain, string(overflowUp)) || strings.Contains(plain, string(overflowDown)) {
		t.Error("no overflow indicators expected when every job fits")
	}
	if n := len(strings.Split(plain, "\n")); n > 17 {
		t.Errorf("rendered height = %d, want <=17", n)
	}
}

func TestRenderOverflowBothIndicators(t *testing.T) {
	th := dialog.DefaultTheme()
	jobsList := []Job{
		{ID: "a", Title: "Job A", Message: "msg a", Percent: 10.0, Icon: "glyph:tick"},
		{ID: "b", Title: "Job B", Message: "msg b", Percent: 20.0, Icon: "glyph:tick"},
		{ID: "c", Title: "Job C", Message: "msg c", Percent: 30.0, Icon: "glyph:tick"},
		{ID: "d", Title: "Job D", Message: "msg d", Percent: 40.0, Icon: "glyph:tick"},
	}
	// cursor=2 centers the window on job C, leaving jobs both above (A) and
	// below (D) the visible window: both overflow indicators must show.
	plain := strip(Render(jobsList, 2, 50, th, testResolver()))

	if !strings.Contains(plain, string(overflowUp)) {
		t.Error("up overflow indicator missing")
	}
	if !strings.Contains(plain, string(overflowDown)) {
		t.Error("down overflow indicator missing")
	}
	if strings.Contains(plain, "msg a") || strings.Contains(plain, "msg d") {
		t.Error("jobs outside the window must not render")
	}
	if !strings.Contains(plain, "msg b") || !strings.Contains(plain, "msg c") {
		t.Error("jobs inside the window must render")
	}
	if n := len(strings.Split(plain, "\n")); n > 17 {
		t.Errorf("rendered height = %d, want <=17 (got %d)", n, n)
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
			plain := strip(Render(jobsList, cursor, 50, th, testResolver()))
			if h := len(strings.Split(plain, "\n")); h > 17 {
				t.Fatalf("n=%d cursor=%d: height=%d, want <=17", n, cursor, h)
			}
		}
	}
}
