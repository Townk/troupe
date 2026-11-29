package dialog

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/Townk/troupe/theme"
)

const (
	frameHPad   = 2 // left/right padding inside the outer border
	frameBorder = 2 // the rounded outer border, left + right cells
)

// renderFrame composes the single outer-bordered modal: padding gap, the ▓▓▓
// title, the rule, an inset gap, the body sections (joined by inset gaps),
// another inset gap, then the hint — all inside one rounded border whose color
// follows the variant. body sections and hint are already-styled strings. width
// is the full pane width; the rule spans it exactly so the border width == width.
func renderFrame(t Theme, variant, title string, body []string, hint string, width, padding, inset int) string {
	return renderFrameH(t, variant, title, body, hint, width, padding, inset, frameHPad)
}

// renderFrameH is renderFrame with hpad blank columns inside each side of
// the border instead of frameHPad.
func renderFrameH(t Theme, variant, title string, body []string, hint string, width, padding, inset, hpad int) string {
	innerW := width - frameBorder - 2*hpad
	if innerW < 1 {
		innerW = 1
	}
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(t.titleColor(variant)))
	ruleStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Rule))

	var rows []string
	if title != "" {
		rows = append(rows,
			titleStyle.Render("▓▓▓ "+title),
			ruleStyle.Render(strings.Repeat("━", innerW)),
		)
		rows = appendBlanks(rows, inset)
	}
	for i, sec := range body {
		if i > 0 {
			rows = appendBlanks(rows, inset)
		}
		rows = append(rows, sec)
	}
	rows = appendBlanks(rows, inset)
	rows = append(rows, hint)

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(t.variantColor(variant))).
		Background(lipgloss.Color(theme.Mantle)).
		BorderBackground(lipgloss.Color(theme.Mantle)).
		// Top padding only: the hint sits directly above the bottom border (no
		// trailing blank line between the hint row and the closing ╰──╯).
		Padding(padding, hpad, 0, hpad).
		Render(strings.Join(rows, "\n"))
}

// renderFrameless composes the same title/rule/body/hint content as
// renderFrame, with the same background-bleed discipline (padding still
// carries the Mantle fill so it paints edge-to-edge), but omits the outer
// rounded border entirely — for pane hosts (e.g. a tmux floating pane) whose
// own chrome already frames the content, so troupe's border would double up
// with the host's. Because there is no border, width is the exact total
// content width: only the horizontal padding is subtracted, not frameBorder
// (contrast renderFrame's innerW, which subtracts both).
func renderFrameless(t Theme, variant, title string, body []string, hint string, width, padding, inset int) string {
	return renderFramelessH(t, variant, title, body, hint, width, padding, inset, frameHPad, 0)
}

// renderFramelessH is renderFrameless with hpad blank columns on each side
// instead of frameHPad (0: the content meets the host pane's edges), and
// bottom blank rows under the hint.
func renderFramelessH(t Theme, variant, title string, body []string, hint string, width, padding, inset, hpad, bottom int) string {
	innerW := width - 2*hpad
	if innerW < 1 {
		innerW = 1
	}
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(t.titleColor(variant)))
	ruleStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Rule))

	var rows []string
	if title != "" {
		rows = append(rows,
			titleStyle.Render("▓▓▓ "+title),
			ruleStyle.Render(strings.Repeat("━", innerW)),
		)
		rows = appendBlanks(rows, inset)
	}
	for i, sec := range body {
		if i > 0 {
			rows = appendBlanks(rows, inset)
		}
		rows = append(rows, sec)
	}
	rows = appendBlanks(rows, inset)
	rows = append(rows, hint)

	return lipgloss.NewStyle().
		Background(lipgloss.Color(theme.Mantle)).
		// Top padding, plus `bottom` rows under the hint (0 for jobs, whose
		// hint sits on the pane's last row as in renderFrame); no border
		// chrome for the host's own pane border to double up with.
		Padding(padding, hpad, bottom, hpad).
		Render(strings.Join(rows, "\n"))
}

// RenderFrameless composes the same host-chrome-free content renderFrameless
// does, exported so jobs (the pane-hosted dashboard) can reuse it instead of
// duplicating the title/rule/body/hint composition and background-bleed
// discipline.
func RenderFrameless(t Theme, variant, title string, body []string, hint string, width, padding, inset int) string {
	return renderFrameless(t, variant, title, body, hint, width, padding, inset)
}

// InnerWidthFrameless returns the content width available for a frameless
// pane render of the given total width — width minus only the horizontal
// padding (no border subtraction, unlike InnerWidth), mirroring
// renderFrameless's own accounting so callers (jobs' NaturalBarWidth/Measure
// paths) size content identically to what RenderFrameless will actually
// produce.
func InnerWidthFrameless(width int) int {
	w := width - 2*frameHPad
	if w < 1 {
		w = 1
	}
	return w
}

// AskInnerWidth returns the ask dialog's inner content width — the fixed
// float width minus the outer border and both horizontal paddings — so
// callers (e.g. the confirm gate's variable list) can wrap text to the exact
// dialog geometry without hard-coding it.
func AskInnerWidth() int {
	return FloatWidthDefault - frameBorder - 2*frameHPad
}

// InnerWidth returns the content width available inside the frame chrome for
// a pane of the given total width — the same accounting AskInnerWidth uses
// for the fixed float width, generalized to an arbitrary width so other
// troupe widgets (e.g. jobs) can size their content without duplicating the
// frameBorder/frameHPad constants.
func InnerWidth(width int) int {
	w := width - frameBorder - 2*frameHPad
	if w < 1 {
		w = 1
	}
	return w
}

// RenderFrame composes the same outer-bordered modal chrome every ask dialog
// uses (renderFrame) — title/rule, body sections, hint, background-bleed
// discipline included — exported so other troupe widgets (e.g. jobs) reuse
// the exact chrome instead of duplicating it.
func RenderFrame(t Theme, variant, title string, body []string, hint string, width, padding, inset int) string {
	return renderFrame(t, variant, title, body, hint, width, padding, inset)
}

// frameChrome returns the renderer for a dialog's chrome: the rounded outer
// border (renderFrame), or none (renderFrameless) for a host whose pane is
// already the modal — a Rex layer, say — where troupe's border only doubles
// up and, while the host animates a resize, shows half-drawn box edges.
// hpad is the blank columns inside each side (frameHPad unless --hpad).
func frameChrome(frameless bool) func(Theme, string, string, []string, string, int, int, int, int) string {
	if frameless {
		// A borderless dialog pads its bottom as it pads its top: with no
		// border line closing it under the hint, the host pane's edge does,
		// and the gap there should match the one above the title.
		return func(t Theme, variant, title string, body []string, hint string, width, padding, inset, hpad int) string {
			return renderFramelessH(t, variant, title, body, hint, width, padding, inset, hpad, padding)
		}
	}
	return renderFrameH
}

// chromeInnerW is the content width inside a dialog's chrome at a pane width:
// both horizontal paddings (hpad each), plus the border cells when framed.
// Never < 1.
func chromeInnerW(width int, frameless bool, hpad int) int {
	w := width - 2*hpad
	if !frameless {
		w -= frameBorder
	}
	if w < 1 {
		w = 1
	}
	return w
}

func appendBlanks(rows []string, n int) []string {
	for i := 0; i < n; i++ {
		rows = append(rows, "")
	}
	return rows
}
