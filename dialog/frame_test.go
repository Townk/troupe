package dialog

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

func TestRenderFrameStructure(t *testing.T) {
	out := renderFrame(defaultTheme(), "default", "Quit Session",
		[]string{"Body line"}, "hint here", 40, 1, 1)
	lines := strings.Split(strip(out), "\n")
	if !strings.HasPrefix(lines[0], "╭") || !strings.HasSuffix(lines[0], "╮") {
		t.Fatalf("first line must be the rounded border top, got %q", lines[0])
	}
	if last := lines[len(lines)-1]; !strings.HasPrefix(last, "╰") {
		t.Fatalf("last line must be the rounded border bottom, got %q", last)
	}
	// The hint sits DIRECTLY above the bottom border — no trailing padding blank
	// between the hint row and the closing ╰──╯.
	if above := lines[len(lines)-2]; !strings.Contains(above, "hint here") {
		t.Fatalf("hint must be the line directly above the bottom border, got %q", above)
	}
	plain := strip(out)
	for _, want := range []string{"▓▓▓ Quit Session", "━", "Body line", "hint here"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("frame missing %q", want)
		}
	}
}

func TestRenderFrameWidth(t *testing.T) {
	out := renderFrame(defaultTheme(), "default", "T", []string{"x"}, "h", 40, 1, 1)
	for i, l := range strings.Split(out, "\n") {
		if w := lipgloss.Width(l); w != 40 {
			t.Fatalf("line %d width = %d, want 40: %q", i, w, strip(l))
		}
	}
}

func TestRenderFrameEmptyTitle(t *testing.T) {
	// Empty title → no ▓▓▓ header and no ━ rule; body must still render.
	out := renderFrame(defaultTheme(), "default", "", []string{"Body only"}, "hint", 40, 1, 1)
	plain := strip(out)
	if strings.Contains(plain, "▓▓▓") {
		t.Fatal("empty title must not render the ▓▓▓ header")
	}
	if strings.Contains(plain, "━") {
		t.Fatal("empty title must not render the ━ rule")
	}
	if !strings.Contains(plain, "Body only") {
		t.Fatal("body must still render when title is empty")
	}
	if !strings.Contains(plain, "hint") {
		t.Fatal("hint must still render when title is empty")
	}
}

func TestRenderFrameNonEmptyTitleHasBoth(t *testing.T) {
	// Non-empty title → both ▓▓▓ header and ━ rule present.
	out := renderFrame(defaultTheme(), "default", "My Header", []string{"Body"}, "hint", 40, 1, 1)
	plain := strip(out)
	if !strings.Contains(plain, "▓▓▓ My Header") {
		t.Fatal("non-empty title must render ▓▓▓ header")
	}
	if !strings.Contains(plain, "━") {
		t.Fatal("non-empty title must render ━ rule")
	}
}

func TestRenderFrame_HasMantleBackground(t *testing.T) {
	out := renderFrame(defaultTheme(), "default", "Title", []string{"body"}, "hint", 40, 1, 1)
	// mantle bg SGR: #181825 = R24 G24 B37 → \x1b[48;2;24;24;37m
	if !strings.Contains(out, "\x1b[48;2;24;24;37m") {
		t.Fatalf("renderFrame missing mantle background:\n%q", out)
	}
}

func TestRenderFramePaddingRows(t *testing.T) {
	// padding=2 adds two blank rows just inside the top and bottom borders.
	// Each blank padding row must still be enclosed by the continuous border:
	// it starts with │, ends with │, and everything in between is spaces.
	out := strip(renderFrame(defaultTheme(), "default", "T", []string{"B"}, "h", 30, 2, 1))
	lines := strings.Split(out, "\n")
	// line[0]=border top, line[1]/line[2]=padding blanks, line[3]=title
	for _, idx := range []int{1, 2} {
		l := lines[idx]
		if !strings.HasPrefix(l, "│") || !strings.HasSuffix(l, "│") {
			t.Fatalf("padding row %d must be enclosed by │...│, got %q", idx, l)
		}
		inner := l[len("│") : len(l)-len("│")]
		if strings.TrimSpace(inner) != "" {
			t.Fatalf("padding row %d inner must be all spaces, got %q", idx, inner)
		}
	}
	if !strings.Contains(lines[3], "▓▓▓ T") {
		t.Fatalf("title must follow the padding rows, got %q", lines[3])
	}
}

// TestFramelessFormHasNoBorder: --no-frame drops the rounded border's two
// rows and two columns, and pads the bottom as the top (--padding rows); the
// content gains the two border cells of width.
func TestFramelessFormHasNoBorder(t *testing.T) {
	o := FormOptions{Theme: defaultTheme(), Title: "New agent", Padding: 1, Inset: 1, Width: 54,
		Fields: []FormFieldSpec{{Key: "folder", Type: "line", Prompt: "Folder"}}}
	framed := MeasureForm(o)
	o.Frameless = true
	if got := MeasureForm(o); got != framed-2+o.Padding {
		t.Fatalf("frameless height = %d, want framed %d − 2 + padding %d", got, framed, o.Padding)
	}
	m := buildFormModelFromSpecs(o)
	m.width = o.Width
	// The field's own input box keeps its border; only the outer edges go.
	lines := strings.Split(strip(m.render()), "\n")
	for i, l := range lines {
		r := []rune(l)
		if len(r) != o.Width {
			t.Fatalf("line %d is %d cells, want the full width %d: %q", i, len(r), o.Width, l)
		}
		for _, c := range []rune{r[0], r[len(r)-1]} {
			if strings.ContainsRune("╭╮╰╯│─", c) {
				t.Fatalf("frameless line %d still has an outer border cell: %q", i, l)
			}
		}
	}
	if m.innerW() != o.Width-2*frameHPad {
		t.Fatalf("frameless innerW = %d, want %d", m.innerW(), o.Width-2*frameHPad)
	}
}

// TestFramelessLineAndConfirmMeasure: the single-field dialogs lose the same
// two border rows and gain the bottom padding row.
func TestFramelessLineAndConfirmMeasure(t *testing.T) {
	l := LineOptions{Theme: defaultTheme(), Title: "Rename", Prompt: "New name", Padding: 1, Inset: 1, Width: 54}
	c := ConfirmOptions{Theme: defaultTheme(), Title: "Stop agent", Prompt: "Stop it?", Padding: 1, Inset: 1, Width: 54}
	lf, cf := MeasureLine(l), MeasureConfirm(c)
	l.Frameless, c.Frameless = true, true
	if MeasureLine(l) != lf-1 || MeasureConfirm(c) != cf-1 {
		t.Fatalf("frameless line/confirm = %d/%d, want %d/%d", MeasureLine(l), MeasureConfirm(c), lf-1, cf-1)
	}
}

// TestHPadZeroFrameless: --hpad 0 --no-frame --padding 0 puts the title on
// the first row and the content against both edges.
func TestHPadZeroFrameless(t *testing.T) {
	zero := 0
	o := FormOptions{Theme: defaultTheme(), Title: "New agent", Padding: 0, Inset: 1, Width: 54,
		Frameless: true, HPad: &zero,
		Fields: []FormFieldSpec{{Key: "folder", Type: "line", Prompt: "Folder"}}}
	m := buildFormModelFromSpecs(o)
	m.width = o.Width
	if m.innerW() != o.Width {
		t.Fatalf("innerW = %d, want the full width %d", m.innerW(), o.Width)
	}
	lines := strings.Split(strip(m.render()), "\n")
	if !strings.HasPrefix(lines[0], "▓▓▓ New agent") {
		t.Fatalf("first row must be the title at column 0, got %q", lines[0])
	}
	if r := []rune(lines[1]); len(r) != o.Width || r[0] != '━' || r[len(r)-1] != '━' {
		t.Fatalf("the rule must span the full width edge to edge, got %q", lines[1])
	}
	def := o
	def.HPad = nil
	if d := buildFormModelFromSpecs(def); chromeInnerW(54, true, d.hpad) != 54-2*frameHPad {
		t.Fatal("nil HPad must keep the default padding")
	}
}

// TestFramelessPadsBottomLikeTop: a borderless dialog has as many blank rows
// under the hint as above the title; the bordered one keeps none under it.
func TestFramelessPadsBottomLikeTop(t *testing.T) {
	two := 2
	o := LineOptions{Theme: defaultTheme(), Title: "Rename", Prompt: "New name", Padding: 1, Inset: 1, Width: 54, Frameless: true, HPad: &two}
	m := newInputModel(o.Theme, "default", o.Title, o.Prompt, "", "", 1, o.Padding, o.Inset, true, "")
	m.frameless, m.hpad, m.width = true, 2, o.Width
	m.resize()
	lines := strings.Split(strip(m.render()), "\n")
	if strings.TrimSpace(lines[0]) != "" || strings.TrimSpace(lines[len(lines)-1]) != "" {
		t.Fatalf("want one blank row at the top and at the bottom:\n%s", strings.Join(lines, "\n"))
	}
	if !strings.Contains(lines[1], "▓▓▓ Rename") || strings.TrimSpace(lines[len(lines)-2]) == "" {
		t.Fatalf("title must follow the top row and the hint precede the bottom one:\n%s", strings.Join(lines, "\n"))
	}
}
