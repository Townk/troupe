package dialog

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

type hookCall struct{ height, width int }

// stubResizeHook replaces the hook runner with a recorder (no `sh -c`).
func stubResizeHook(t *testing.T) *[]hookCall {
	t.Helper()
	orig := runDialogResizeHook
	var calls []hookCall
	runDialogResizeHook = func(_ string, h, w int) tea.Cmd {
		calls = append(calls, hookCall{h, w})
		return nil
	}
	t.Cleanup(func() { runDialogResizeHook = orig })
	return &calls
}

func hookFormOptions(fields ...FormFieldSpec) FormOptions {
	return FormOptions{Theme: defaultTheme(), Title: "New agent", Fields: fields, Padding: 1, Inset: 1, Width: 64}
}

// step feeds msg to the wrapped model, then the debounce's confirming tick.
func step(t *testing.T, m tea.Model, msgs ...tea.Msg) tea.Model {
	t.Helper()
	for _, msg := range msgs {
		m, _ = m.Update(msg)
	}
	m, _ = m.Update(resizeDebounceMsg{})
	return m
}

// frameHeightAt is the form's full-frame height with focus on field i.
func frameHeightAt(o FormOptions, i int) int {
	m := buildFormModelFromSpecs(o)
	m.width = o.Width
	m.focus = i
	h, _ := m.hookFrame()
	return h
}

// TestResizeHookFormFocusChanges: a form launched at its --measure height
// (the tallest field) reports its line field's shorter frame at startup,
// the text field's taller frame when focus moves there, and the shorter one
// again on the way back — each once, with the pane width as %w.
func TestResizeHookFormFocusChanges(t *testing.T) {
	calls := stubResizeHook(t)
	o := hookFormOptions(
		FormFieldSpec{Key: "folder", Type: "line", Prompt: "Folder"},
		FormFieldSpec{Key: "prompt", Type: "text", Prompt: "Prompt", Height: 6},
	)
	lineH, textH := frameHeightAt(o, 0), frameHeightAt(o, 1)
	if lineH >= textH || MeasureForm(o) != textH {
		t.Fatalf("fixture: lineH=%d textH=%d measure=%d, want line < text == measure", lineH, textH, MeasureForm(o))
	}

	m := withResizeHook(buildFormModelFromSpecs(o), "rex resize %h %w")
	m = step(t, m, tea.WindowSizeMsg{Width: 64, Height: textH})
	want := []hookCall{{lineH, 64}}
	assertCalls(t, *calls, want, "startup on the shorter first field")

	m = step(t, m, tea.KeyPressMsg{Code: tea.KeyTab})
	want = append(want, hookCall{textH, 64})
	assertCalls(t, *calls, want, "focus moved to the taller text field")

	m = step(t, m, tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	want = append(want, hookCall{lineH, 64})
	assertCalls(t, *calls, want, "focus moved back to the line field")

	// Stable: more ticks/keys that don't change the height never refire.
	step(t, m, tea.KeyPressMsg{Code: 'x', Text: "x"})
	assertCalls(t, *calls, want, "stable height")
}

// TestResizeHookNoFireWhenFirstFrameMatchesMeasure: a first frame already
// at the --measure height (the tallest field is first) reports nothing.
func TestResizeHookNoFireWhenFirstFrameMatchesMeasure(t *testing.T) {
	calls := stubResizeHook(t)
	o := hookFormOptions(
		FormFieldSpec{Key: "prompt", Type: "text", Height: 6},
		FormFieldSpec{Key: "folder", Type: "line"},
	)
	step(t, withResizeHook(buildFormModelFromSpecs(o), "x"), tea.WindowSizeMsg{Width: 64, Height: 30})
	assertCalls(t, *calls, nil, "first frame == measure")
}

// TestResizeHookNoEnvNeverWraps: an empty template (TROUPE_RESIZE_CMD
// unset/empty) leaves the model untouched, so nothing can ever fire.
func TestResizeHookNoEnvNeverWraps(t *testing.T) {
	calls := stubResizeHook(t)
	o := hookFormOptions(
		FormFieldSpec{Key: "folder", Type: "line"},
		FormFieldSpec{Key: "prompt", Type: "text", Height: 6},
	)
	m := withResizeHook(buildFormModelFromSpecs(o), "")
	if _, ok := m.(formModel); !ok {
		t.Fatalf("empty template wrapped the model: %T", m)
	}
	m = step(t, m, tea.WindowSizeMsg{Width: 64, Height: 30})
	step(t, m, tea.KeyPressMsg{Code: tea.KeyTab})
	assertCalls(t, *calls, nil, "no env")
}

// TestResizeHookNotAfterSubmit: a height change pending when the form is
// submitted (and its confirming tick arriving afterwards) never fires.
func TestResizeHookNotAfterSubmit(t *testing.T) {
	calls := stubResizeHook(t)
	o := hookFormOptions(
		FormFieldSpec{Key: "prompt", Type: "text", Height: 6, Value: "x"},
		FormFieldSpec{Key: "folder", Type: "line", Value: "y"},
	)
	m := withResizeHook(buildFormModelFromSpecs(o), "x")
	m = step(t, m, tea.WindowSizeMsg{Width: 64, Height: 30})
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab}) // arms (line field is shorter)
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if fm := unwrapResizeHook(m).(formModel); !fm.submitted {
		t.Fatal("fixture: Enter on the filled form must submit")
	}
	step(t, m)
	assertCalls(t, *calls, nil, "after submit")
}

// TestResizeHookNotAfterCancel: same for a cancelled single-field dialog.
func TestResizeHookNotAfterCancel(t *testing.T) {
	calls := stubResizeHook(t)
	m := withResizeHook(newInputModel(defaultTheme(), "default", "T", "p", "", "", 1, 1, 1, true, ""), "x")
	m = step(t, m, tea.WindowSizeMsg{Width: 64, Height: 30})
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = step(t, m, tea.WindowSizeMsg{Width: 20, Height: 30}) // would re-wrap: taller
	step(t, m)
	assertCalls(t, *calls, nil, "after cancel")
}

func assertCalls(t *testing.T, got, want []hookCall, when string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: hook calls = %+v, want %+v", when, got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("%s: hook calls = %+v, want %+v", when, got, want)
		}
	}
}
