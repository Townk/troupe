package dialog

import (
	"os"
	"os/exec"

	tea "charm.land/bubbletea/v2"
)

// TROUPE_CANCEL_ON_BLUR: when set (non-empty), a dialog that loses focus
// ends unanswered, as if Esc had been pressed. For a host that floats the
// dialog over something the user can click (a Rex layer): a click outside
// closes it instead of leaving it open behind. Like TROUPE_RESIZE_CMD it is
// a transparent wrapper; unset, nothing is wrapped.
//
// The wrapper turns the terminal's focus reporting on (View.ReportFocus).
// On a blur it hands the dialog an Esc; when that alone does not end it —
// Esc in a text field or a choose list's "other" entry first leaves the
// field — it quits, and every runner reads a dialog that was never
// submitted as cancelled. A fifo-driven input reports its cancel through
// the fifo on that same Esc.
//
// TROUPE_BLUR_CMD: a shell command (run with `sh -c`) the dialog runs the
// moment it loses focus, before it cancels — for a host that has to act on
// the click at once rather than after the dialog's teardown (the agents
// panel closes with its dialog). It runs to completion, so keep it short;
// its failure is ignored. It works with or without TROUPE_CANCEL_ON_BLUR.

func cancelOnBlur() bool { return os.Getenv("TROUPE_CANCEL_ON_BLUR") != "" }

func blurCmd() string { return os.Getenv("TROUPE_BLUR_CMD") }

type blurCancelModel struct {
	inner  tea.Model
	cancel bool   // a blur ends the dialog unanswered
	hook   string // run on a blur, before anything else
}

func withBlurCancel(m tea.Model, cancel bool, hook string) tea.Model {
	if !cancel && hook == "" {
		return m
	}
	return blurCancelModel{inner: m, cancel: cancel, hook: hook}
}

func unwrapBlurCancel(m tea.Model) tea.Model {
	if b, ok := m.(blurCancelModel); ok {
		return b.inner
	}
	return m
}

func (b blurCancelModel) Init() tea.Cmd { return b.inner.Init() }

func (b blurCancelModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	_, blur := msg.(tea.BlurMsg)
	if blur && b.hook != "" {
		_ = exec.Command("sh", "-c", b.hook).Run()
	}
	if !blur || !b.cancel {
		inner, cmd := b.inner.Update(msg)
		b.inner = inner
		return b, cmd
	}
	inner, cmd := b.inner.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	b.inner = inner
	if t, ok := unwrapResizeHook(inner).(resizeHookTarget); ok && t.hookDone() {
		return b, cmd
	}
	return b, tea.Batch(cmd, tea.Quit)
}

func (b blurCancelModel) View() tea.View {
	v := b.inner.View()
	v.ReportFocus = true
	return v
}
