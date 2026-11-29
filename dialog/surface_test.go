package dialog

import (
	"strings"
	"testing"
)

// TestThemeSurfaceBacksEveryDialog: --theme-surface is the dialog's
// background. Every kind, framed and frameless, paints it and never the
// built-in Mantle it replaces.
func TestThemeSurfaceBacksEveryDialog(t *testing.T) {
	const surfaceBG, mantleBG = "48;2;40;40;57", "48;2;24;24;37" // #282839, #181825
	th := defaultTheme()
	th.Surface = "#282839"
	models := map[string]func() string{}
	for _, frameless := range []bool{false, true} {
		fl := frameless
		suffix := map[bool]string{false: " framed", true: " frameless"}[fl]
		withModel := func(m model) func() string {
			m.frameless, m.width = fl, 60
			return func() string { return m.render() }
		}
		models["line"+suffix] = withModel(newInputModel(th, "default", "T", "Prompt", "", "", 1, 1, 1, true, ""))
		models["text"+suffix] = withModel(newInputModel(th, "default", "T", "Prompt", "", "", 4, 1, 1, false, ""))
		models["choose"+suffix] = withModel(newChooseModel(th, "default", "T", "Pick", []string{"a", "b"}, false, "", 1, 1))
		models["confirm"+suffix] = withModel(newConfirmModel(th, "default", "T", "Sure?", "Yes", "No", false, 1, 1))
		fm := newFormModel(th, "T", []formField{{"a", "line", "A", ""}, {"b", "choose", "B", "x\x1dy"}}, 1, 1)
		fm.frameless, fm.width = fl, 60
		models["form"+suffix] = func() string { return fm.render() }
	}
	for name, render := range models {
		out := render()
		if !strings.Contains(out, surfaceBG) {
			t.Errorf("%s: no --theme-surface background in:\n%q", name, out)
		}
		if strings.Contains(out, mantleBG) {
			t.Errorf("%s: still paints the built-in Mantle:\n%q", name, out)
		}
	}
}

// TestThemeSurfaceDefaultsToMantle: without the flag nothing changes.
func TestThemeSurfaceDefaultsToMantle(t *testing.T) {
	if got := defaultTheme().Surface; got != "#181825" {
		t.Fatalf("default Surface = %q, want Mantle #181825", got)
	}
}
