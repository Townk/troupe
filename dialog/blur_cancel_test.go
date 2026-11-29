package dialog

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// drive runs Update for each msg and reports whether any returned command
// was (or batched) tea.Quit.
func drive(m tea.Model, msgs ...tea.Msg) (tea.Model, bool) {
	quit := false
	for _, msg := range msgs {
		var cmd tea.Cmd
		m, cmd = m.Update(msg)
		quit = quit || quitsIn(cmd)
	}
	return m, quit
}

func quitsIn(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	switch msg := cmd().(type) {
	case tea.QuitMsg:
		return true
	case tea.BatchMsg:
		for _, c := range msg {
			if quitsIn(c) {
				return true
			}
		}
	}
	return false
}

func blurTestForm() formModel {
	return newFormModel(defaultTheme(), "T", []formField{
		{"a", "line", "A", ""}, {"b", "text", "B", ""},
	}, 1, 1)
}

// TestBlurCancelsEveryDialog: with the wrapper on, losing focus ends the
// dialog unanswered, as Esc does — even where Esc alone would only leave a
// field (the form's text field).
func TestBlurCancelsEveryDialog(t *testing.T) {
	line := newInputModel(defaultTheme(), "default", "T", "p", "", "", 1, 1, 1, true, "")
	m, quit := drive(withBlurCancel(line, true), tea.BlurMsg{})
	if !quit || unwrapBlurCancel(m).(model).submitted {
		t.Fatal("line: a blur must end it unanswered")
	}

	form := blurTestForm()
	form.focus = 1 // the text field
	m, quit = drive(withBlurCancel(form, true), keyMsg('h'), tea.BlurMsg{})
	if !quit || unwrapBlurCancel(m).(formModel).submitted {
		t.Fatal("form: a blur in its text field must end it unanswered")
	}

	confirm := newConfirmModel(defaultTheme(), "danger", "T", "Stop?", "Yes", "No", false, 1, 1)
	m, quit = drive(withBlurCancel(confirm, true), tea.BlurMsg{})
	if !quit || unwrapBlurCancel(m).(model).submitted {
		t.Fatal("confirm: a blur must end it unanswered, never as a yes")
	}
}

// TestBlurCancelReportsFocus: the wrapper turns focus reporting on, which is
// what makes the terminal send the blur at all; a focus gain does nothing.
func TestBlurCancelReportsFocus(t *testing.T) {
	m := withBlurCancel(blurTestForm(), true)
	if !m.View().ReportFocus {
		t.Fatal("focus reporting must be on")
	}
	if _, quit := drive(m, tea.FocusMsg{}); quit {
		t.Fatal("a focus gain must not end the dialog")
	}
}

// TestBlurCancelOff: without TROUPE_CANCEL_ON_BLUR nothing is wrapped.
func TestBlurCancelOff(t *testing.T) {
	f := blurTestForm()
	if _, ok := withBlurCancel(f, false).(formModel); !ok {
		t.Fatal("off: the model must not be wrapped")
	}
	t.Setenv("TROUPE_CANCEL_ON_BLUR", "")
	if cancelOnBlur() {
		t.Fatal("empty env: off")
	}
	t.Setenv("TROUPE_CANCEL_ON_BLUR", "1")
	if !cancelOnBlur() {
		t.Fatal("set env: on")
	}
}
