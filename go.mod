module github.com/Townk/troupe

go 1.26.4

// Dialog subtree dependency set, transcribed from ai-playbook's go.mod
// (the donor for the extraction in Task 2). Final list — including any
// transitive/indirect entries and go.sum — is settled by `go mod tidy`
// once the packages that import them exist (Task 2); this seed exists so
// the module is well-formed at this commit.
require (
	charm.land/bubbles/v2 v2.1.0
	charm.land/bubbletea/v2 v2.0.7
	charm.land/lipgloss/v2 v2.0.4
	github.com/charmbracelet/colorprofile v0.4.3
	github.com/mattn/go-runewidth v0.0.23
)

require github.com/golangci/golangci-lint/v2 v2.12.2 // indirect

tool github.com/golangci/golangci-lint/v2/cmd/golangci-lint
