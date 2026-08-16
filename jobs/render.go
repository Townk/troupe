// render.go is the widget's pure layout: turning a job list + cursor
// position into the exact rendered string, per spec §6. Every function here
// is a pure function of its arguments (no I/O, no time, no randomness) so
// the rendering contract can be pinned with plain table tests.
package jobs

import (
	"fmt"
	"math"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/clipperhouse/displaywidth"

	"github.com/Townk/troupe/dialog"
	"github.com/Townk/troupe/theme"
)

// Glyphs the rendering contract pins verbatim (spec §6). Written as \u/\U
// escapes — not literal runes — so the source stays byte-stable regardless
// of editor font/encoding and immune to copy/paste mangling of Private-Use
// codepoints; the name documents what each one is.
const (
	cursorGlyph  = '➜'          // ➜ — the selected-row cursor
	barFillGlyph = '█'          // █ — bar fill
	barBaseGlyph = '▔'          // ▔ — bar baseline / under-rule
	barCapLeft   = '\U0001fb7d' // 🭽 — bar left cap (0% only)
	barCapRight  = '\U0001fb7e' // 🭾 — bar right cap (any partial fill)
	overflowUp   = '\U0010f077' // 􏁷 — more jobs above the window
	overflowDown = '\U0010f078' // 􏁸 — more jobs below the window
	hintDismiss  = '\U000f12b7' // 󱊷 — dismiss key glyph
	hintCtrl     = '\U000f0634' // 󰘴 — ctrl modifier glyph (cancel: ctrl+C)
	hintEnter    = '\U000f0311' // 󰌑 — enter key glyph (logs)
)

// Title is the frame's fixed title ("▓▓▓ Job runner").
const Title = "Job runner"

// Layout constants (spec §6): fixed-width columns around the variable-width
// bar, and the entries-at-once budget that keeps the total render at or
// under the 17-row ceiling even when both overflow indicators are showing
// (2 fixed indicator rows + maxVisible*3 entry rows + the frame chrome's own
// fixed overhead must stay <=17 — see TestRowBudget).
const (
	jobsPadding   = 1
	jobsInset     = 1
	marginW       = 2 // left margin before the cursor/icon column
	gapW          = 2 // gap between gutter columns
	iconW         = 1
	cursorColW    = 1
	percentFieldW = 6 // right-aligned field, wide enough for "100.0%"
	maxVisible    = 2 // job entries shown at once
)

// indeterminatePercent is rendered in the percent field when a job's percent
// is negative (spec: "negative = indeterminate"). The spec pins the DATA
// rule but not a glyph for it; this is this widget's rendering choice.
const indeterminatePercent = "⋯" // ⋯

// cols is the resolved column layout for one job list render: it depends
// only on whether a cursor column is shown at all (>=2 jobs) and the
// available inner width.
type cols struct {
	hasCursor bool
	prefixW   int // columns before the bar starts (== the msg/rule indent)
	barW      int
}

func computeCols(innerW int, hasCursor bool) cols {
	prefix := marginW
	if hasCursor {
		prefix += cursorColW + gapW
	}
	prefix += iconW + gapW
	barW := innerW - prefix - gapW - percentFieldW
	if barW < 1 {
		barW = 1
	}
	return cols{hasCursor: hasCursor, prefixW: prefix, barW: barW}
}

// seg renders one span with the theme foreground fg on the frame's Mantle
// background — every visible cell (including gap spaces) must carry this
// background explicitly, or its style's own SGR reset drops those cells to
// the terminal default instead of the frame's Mantle fill (the same
// background-bleed discipline dialog/theme.go's promptStyle documents).
func seg(fg, text string) string {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(fg)).
		Background(lipgloss.Color(theme.Mantle)).
		Render(text)
}

// renderBar draws one bar: fill over baseline, with the left cap shown only
// at 0%/indeterminate (no known fill) and the right cap shown for any
// partial fill (0% keeps the left cap and drops the right; 100% drops both
// and is solid fill; spec §6).
func renderBar(pct float64, barW int, t dialog.Theme) string {
	if barW <= 0 {
		return ""
	}
	filled := 0
	if pct >= 0 {
		filled = int(math.Round(pct / 100 * float64(barW)))
	}
	switch {
	case filled <= 0:
		if barW == 1 {
			return seg(t.Rule, string(barCapLeft))
		}
		return seg(t.Rule, string(barCapLeft)+strings.Repeat(string(barBaseGlyph), barW-1))
	case filled >= barW:
		return seg(t.Accent, strings.Repeat(string(barFillGlyph), barW))
	default:
		baseline := barW - filled - 1
		return seg(t.Accent, strings.Repeat(string(barFillGlyph), filled)) +
			seg(t.Rule, strings.Repeat(string(barBaseGlyph), baseline)+string(barCapRight))
	}
}

// formatPercent renders the percent field's text (unpadded): "%.1f%%", or
// the indeterminate glyph for a negative pct.
func formatPercent(pct float64) string {
	if pct < 0 {
		return indeterminatePercent
	}
	return fmt.Sprintf("%.1f%%", pct)
}

// padLeft right-aligns s within w display columns (display-width aware, so
// multi-byte glyphs like the indeterminate marker count as their real
// width). s longer than w is returned unpadded.
func padLeft(s string, w int) string {
	n := w - displaywidth.String(s)
	if n <= 0 {
		return s
	}
	return strings.Repeat(" ", n) + s
}

// truncateToWidth shortens s to at most w display columns, appending an
// ellipsis when it must cut. w<=0 yields "".
func truncateToWidth(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if displaywidth.String(s) <= w {
		return s
	}
	return displaywidth.TruncateString(s, w, "…")
}

// entryLines renders one job's 3-row entry: the msg row (message, falling
// back to title, truncated to the available width), the cursor+icon+bar+
// percent row, and the under-rule row.
func entryLines(j Job, isHL bool, c cols, innerW int, t dialog.Theme, resolver IconResolver) [3]string {
	indent := strings.Repeat(" ", c.prefixW)

	// Row 1: message (fallback: title), truncated.
	msg := j.Message
	if msg == "" {
		msg = j.Title
	}
	avail := innerW - c.prefixW
	msgRow := indent + seg(t.Text, truncateToWidth(msg, avail))

	// Row 2: cursor · icon · bar · percent.
	var b strings.Builder
	b.WriteString(seg(t.Text, strings.Repeat(" ", marginW)))
	if c.hasCursor {
		if isHL {
			b.WriteString(seg(t.Accent, string(cursorGlyph)))
		} else {
			b.WriteString(seg(t.Text, " "))
		}
		b.WriteString(seg(t.Text, strings.Repeat(" ", gapW)))
	}
	b.WriteString(seg(t.Text, string(resolver.Resolve(j.Icon))))
	b.WriteString(seg(t.Text, strings.Repeat(" ", gapW)))
	b.WriteString(renderBar(j.Percent, c.barW, t))
	b.WriteString(seg(t.Text, strings.Repeat(" ", gapW)))
	b.WriteString(seg(t.Text, padLeft(formatPercent(j.Percent), percentFieldW)))

	// Row 3: under-rule, spanning from the same indent to the content edge.
	ruleW := innerW - c.prefixW
	var ruleRow string
	if ruleW > 0 {
		ruleRow = indent + seg(t.Muted, strings.Repeat(string(barBaseGlyph), ruleW))
	} else {
		ruleRow = strings.TrimRight(indent, " ")
	}

	return [3]string{msgRow, b.String(), ruleRow}
}

// centerGlyph centers a single glyph within innerW columns, muted-colored,
// used for the overflow indicator rows.
func centerGlyph(g rune, innerW int, t dialog.Theme) string {
	gs := string(g)
	w := displaywidth.String(gs)
	left := (innerW - w) / 2
	if left < 0 {
		left = 0
	}
	return strings.Repeat(" ", left) + seg(t.Muted, gs)
}

// windowBounds returns the visible-window slice [start,end) over total items
// centered on cursor, and whether the up/down overflow indicators should
// show — transcribed from dialog's chooseField.windowBounds (dialog/
// field_choose.go), operating on job count instead of option-row count.
func windowBounds(total, cursor, maxVis int) (start, end int, showUp, showDown bool) {
	start, end = 0, total
	if total > maxVis {
		start = cursor - maxVis/2
		if start < 0 {
			start = 0
		}
		end = start + maxVis
		if end > total {
			end = total
			start = end - maxVis
			if start < 0 {
				start = 0
			}
		}
		showUp = start > 0
		showDown = end < total
	}
	return
}

// keyWordStyles returns the key/word styles a KeyHint segment renders with,
// painting the frame's Mantle background (jobs is always framed).
func keyWordStyles(t dialog.Theme) (key, word lipgloss.Style) {
	key = lipgloss.NewStyle().Foreground(lipgloss.Color(t.Key)).Background(lipgloss.Color(theme.Mantle))
	word = lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted)).Background(lipgloss.Color(theme.Mantle))
	return key, word
}

// footer builds the KeyHint status line: "↑↑↓ navigate" (only when a cursor
// is shown, i.e. >=2 jobs) · dismiss · cancel · logs.
func footer(t dialog.Theme, hasCursor bool) string {
	key, word := keyWordStyles(t)
	sep := word.Render(" · ")
	var segs []string
	if hasCursor {
		segs = append(segs, dialog.KeyHint(key, word, "navigate", "↑↓"))
	}
	segs = append(segs,
		dialog.KeyHint(key, word, "dismiss", string(hintDismiss)),
		dialog.KeyHint(key, word, "cancel", string(hintCtrl), "C"),
		dialog.KeyHint(key, word, "logs", string(hintEnter)),
	)
	return strings.Join(segs, sep)
}

// Render draws the full dashboard: frame chrome (via dialog.RenderFrame, the
// same chrome/background-bleed discipline every ask dialog uses) around the
// centered scroll window of job entries, cursor shown only with >=2 jobs.
// width is the total pane width (border + padding included, like every
// other troupe widget's --width).
func Render(jobsList []Job, cursor, width int, t dialog.Theme, resolver IconResolver) string {
	innerW := dialog.InnerWidth(width)
	hasCursor := len(jobsList) >= 2
	c := computeCols(innerW, hasCursor)

	start, end, showUp, showDown := windowBounds(len(jobsList), cursor, maxVisible)

	var rows []string
	if showUp {
		rows = append(rows, centerGlyph(overflowUp, innerW, t))
	}
	for i := start; i < end; i++ {
		isHL := hasCursor && i == cursor
		lines := entryLines(jobsList[i], isHL, c, innerW, t, resolver)
		rows = append(rows, lines[0], lines[1], lines[2])
	}
	if showDown {
		rows = append(rows, centerGlyph(overflowDown, innerW, t))
	}

	body := strings.Join(rows, "\n")
	hint := footer(t, hasCursor)
	return dialog.RenderFrame(t, "default", Title, []string{body}, hint, width, jobsPadding, jobsInset)
}
