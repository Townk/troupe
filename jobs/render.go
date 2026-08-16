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

// Title is the frame's fixed title ("▓▓▓ Task runner").
const Title = "Task runner"

// emptyMessage is the single centered line shown when the state dir has no
// live job (summoned with none running, or after the last one drains): the
// dashboard stays open (spec §6 rev — the ~1s completed beat and the
// `empty` wire action are retired) rendering this line and the dismiss-only
// footer until ESC/q; a job appearing on a later poll renders live again.
const emptyMessage = "No task running"

// Layout constants (spec §6): fixed-width columns around the variable-width
// bar, and the entries-at-once budget that keeps the total render at or
// under the 17-row ceiling even when both overflow indicators are showing.
// jobsInset=0 (jobs' own chrome cost, not dialog/frame.go's — the frame's
// inset knob just isn't spent here) so the worst case is exactly 17: 2
// borders + 1 top pad (jobsPadding) + title + rule + the up-indicator +
// maxVisible*3 entry rows + the down-indicator + the footer = 2+1+1+1+1+9+1+1
// = 17 — see TestRowBudget. Non-overflow renders (no down-indicator) gain
// one extra blank row ahead of the footer (Render), which still lands well
// under the ceiling since it's one row shy of the down-indicator this case
// doesn't have.
const (
	jobsPadding   = 1
	jobsInset     = 0
	marginW       = 2 // left margin before the cursor/icon column
	gapW          = 2 // gap between gutter columns
	iconW         = 1
	cursorColW    = 1
	percentFieldW = 5 // baseline field width, wide enough for "99.9%" (the
	// widest of the two formats decision b ever emits: "100%" is 4 cols,
	// "99.9%" is 5) — used only to size cols.barW's nominal baseline; each
	// row's actual bar width flexes around its own percent text's length so
	// the gap before it is always exactly gapW, see entryLines' pctText/barW.
	maxVisible = 3 // job entries shown at once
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

// gaugeStyle is the single style the whole bar apparatus renders with: fill,
// baseline, both caps, and the bar's bottom-edge rule (entryLines' row 3)
// all share this one style object, so one hue — default the theme's
// Catppuccin green, live-overridable via --theme-gauge/TROUPE_THEME_GAUGE —
// covers the entire gauge with no per-segment color split.
func gaugeStyle(t dialog.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(t.Gauge)).
		Background(lipgloss.Color(theme.Mantle))
}

// renderBar draws one bar: fill over baseline, with the left cap shown only
// at 0%/indeterminate (no known fill) and the right cap shown for any
// partial fill (0% keeps the left cap and drops the right; 100% drops both
// and is solid fill; spec §6).
func renderBar(pct float64, barW int, t dialog.Theme) string {
	if barW <= 0 {
		return ""
	}
	gauge := gaugeStyle(t)
	filled := 0
	if pct >= 0 {
		filled = int(math.Round(pct / 100 * float64(barW)))
	}
	switch {
	case filled <= 0:
		if barW == 1 {
			return gauge.Render(string(barCapLeft))
		}
		return gauge.Render(string(barCapLeft) + strings.Repeat(string(barBaseGlyph), barW-1))
	case filled >= barW:
		return gauge.Render(strings.Repeat(string(barFillGlyph), barW))
	default:
		baseline := barW - filled - 1
		return gauge.Render(strings.Repeat(string(barFillGlyph), filled) +
			strings.Repeat(string(barBaseGlyph), baseline) + string(barCapRight))
	}
}

// formatPercent renders the percent field's text (unpadded), decision b:
// integer-valued percents render with no decimal ("57%"), fractional
// percents render one decimal ("57.2%"); negative pct is the indeterminate
// glyph.
func formatPercent(pct float64) string {
	if pct < 0 {
		return indeterminatePercent
	}
	if pct == math.Trunc(pct) {
		return fmt.Sprintf("%.0f%%", pct)
	}
	return fmt.Sprintf("%.1f%%", pct)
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

	// Row 2: cursor · icon · bar · percent. The bar's right cap must sit
	// exactly gapW columns from the percent text always: c.barW is the
	// nominal baseline (sized for percentFieldW, the widest percent text),
	// and this row's actual bar width grows by however much shorter than
	// that this particular percent text is — so the fixed gapW gap lands on
	// the text itself, not on a padded field boundary, while the text's
	// right edge still lines up at the same column every row (i.e. still
	// effectively right-aligned to percentFieldW).
	pctText := formatPercent(j.Percent)
	barW := c.barW + percentFieldW - displaywidth.String(pctText)
	if barW < 1 {
		barW = 1
	}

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
	b.WriteString(renderBar(j.Percent, barW, t))
	b.WriteString(seg(t.Text, strings.Repeat(" ", gapW)))
	b.WriteString(seg(t.Text, pctText))

	// Row 3: the bar's own bottom frame edge — exactly this row's bar
	// columns (same width and left offset as row 2's bar segment, in the
	// gauge hue), not the full content width; it must not reach under the
	// percent field (F1: this is the bar's frame, not a screen divider).
	var ruleRow string
	if barW > 0 {
		ruleRow = indent + gaugeStyle(t).Render(strings.Repeat(string(barBaseGlyph), barW))
	} else {
		ruleRow = strings.TrimRight(indent, " ")
	}

	return [3]string{msgRow, b.String(), ruleRow}
}

// centerText centers s within innerW columns, muted-colored — used for the
// overflow indicator rows (a single glyph) and the empty-state message.
func centerText(s string, innerW int, t dialog.Theme) string {
	w := displaywidth.String(s)
	left := (innerW - w) / 2
	if left < 0 {
		left = 0
	}
	return strings.Repeat(" ", left) + seg(t.Muted, s)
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

// hintSep is the separator KeyHint segments join on, in both its plain
// (width-measurement) and styled forms.
const hintSep = " · "

// footerSegment is one candidate KeyHint segment of the footer: a stable
// name (for the degrade order below), its plain text (for width
// measurement), and a render func producing the styled form.
type footerSegment struct {
	name   string
	plain  string
	render func(key, word lipgloss.Style) string
}

// footerDegradeOrder lists segments droppable when the footer doesn't fit
// innerW, right-to-left (spec-adjacent widget contract, the user's layout
// contract): "navigate" first, then "dismiss". "cancel" and "logs" never
// drop — they're the two special-meaning hints (a modal action each), while
// navigate is a plain cursor-movement affordance and dismiss just restates
// ESC/q, both easier to infer without a hint than a chord like Ctrl+C.
var footerDegradeOrder = []string{"navigate", "dismiss"}

// footer builds the KeyHint status line: cancel · logs · dismiss ·
// "↑↓/jk navigate" (only when a cursor is shown, i.e. >=2 jobs) —
// special-meaning hints first. Narrowed, right to left (navigate, then
// dismiss), whenever the full line would exceed innerW, so no rendered row
// ever overflows the requested --width (I3); cancel/logs never drop.
// withActions is false only for the empty state (spec §6 rev): no job is
// selected, so cancel/logs have nothing to act on and the footer is
// dismiss-only.
func footer(t dialog.Theme, hasCursor, withActions bool, innerW int) string {
	key, word := keyWordStyles(t)

	var segs []footerSegment
	if withActions {
		segs = append(segs,
			footerSegment{
				name: "cancel", plain: string(hintCtrl) + " C cancel",
				render: func(key, word lipgloss.Style) string {
					return dialog.KeyHint(key, word, "cancel", string(hintCtrl), "C")
				},
			},
			footerSegment{
				name: "logs", plain: string(hintEnter) + " logs",
				render: func(key, word lipgloss.Style) string { return dialog.KeyHint(key, word, "logs", string(hintEnter)) },
			},
		)
	}
	segs = append(segs, footerSegment{
		name: "dismiss", plain: string(hintDismiss) + " dismiss",
		render: func(key, word lipgloss.Style) string {
			return dialog.KeyHint(key, word, "dismiss", string(hintDismiss))
		},
	})
	if hasCursor {
		segs = append(segs, footerSegment{
			// Compact chord rendering mirroring dialog/choose.go's own
			// "↑↓/jk move" hint: "↑↓" and "jk" both key-colored, "/" and
			// " navigate" muted.
			name: "navigate", plain: "↑↓/jk navigate",
			render: func(key, word lipgloss.Style) string {
				return key.Render("↑↓") + word.Render("/") + dialog.KeyHint(key, word, "navigate", "jk")
			},
		})
	}

	plainWidth := func(list []footerSegment) int {
		w := 0
		for i, s := range list {
			if i > 0 {
				w += displaywidth.String(hintSep)
			}
			w += displaywidth.String(s.plain)
		}
		return w
	}

	for _, dropName := range footerDegradeOrder {
		if innerW <= 0 || plainWidth(segs) <= innerW {
			break
		}
		for i, s := range segs {
			if s.name == dropName {
				segs = append(segs[:i], segs[i+1:]...)
				break
			}
		}
	}

	rendered := make([]string, len(segs))
	for i, s := range segs {
		rendered[i] = s.render(key, word)
	}
	return strings.Join(rendered, word.Render(hintSep))
}

// Render draws the full dashboard: frame chrome (via dialog.RenderFrame, the
// same chrome/background-bleed discipline every ask dialog uses) around the
// centered scroll window of job entries, cursor shown only with >=2 jobs. An
// empty jobsList renders the persistent empty state instead (spec §6 rev):
// a single centered muted emptyMessage line and a dismiss-only footer — no
// auto-close, the caller keeps polling. width is the total pane width
// (border + padding included, like every other troupe widget's --width).
func Render(jobsList []Job, cursor, width int, t dialog.Theme, resolver IconResolver) string {
	innerW := dialog.InnerWidth(width)

	if len(jobsList) == 0 {
		body := centerText(emptyMessage, innerW, t)
		hint := footer(t, false, false, innerW)
		return dialog.RenderFrame(t, "default", Title, []string{body}, hint, width, jobsPadding, jobsInset)
	}

	hasCursor := len(jobsList) >= 2
	c := computeCols(innerW, hasCursor)

	start, end, showUp, showDown := windowBounds(len(jobsList), cursor, maxVisible)

	var rows []string
	if showUp {
		rows = append(rows, centerText(string(overflowUp), innerW, t))
	}
	for i := start; i < end; i++ {
		isHL := hasCursor && i == cursor
		lines := entryLines(jobsList[i], isHL, c, innerW, t, resolver)
		rows = append(rows, lines[0], lines[1], lines[2])
	}
	if showDown {
		rows = append(rows, centerText(string(overflowDown), innerW, t))
	} else {
		// One blank row before the footer — but only when the down-overflow
		// indicator isn't already the last thing shown (the user's mocks:
		// mocks 1-2 have the blank, the overflow mock goes indicator→footer
		// directly). Keeps the non-overflow cases comfortably under the
		// 17-row ceiling while the overflow worst case stays exactly 17.
		rows = append(rows, "")
	}

	body := strings.Join(rows, "\n")
	hint := footer(t, hasCursor, true, innerW)
	return dialog.RenderFrame(t, "default", Title, []string{body}, hint, width, jobsPadding, jobsInset)
}
