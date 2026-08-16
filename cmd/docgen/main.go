// Command docgen generates troupe's man page and zsh completion from the
// internal/cli registry: docs/man/troupe.1 and completions/_troupe. Trimmed
// from ai-playbook's cmd/docgen, which also generated ai-playbook's own
// climeta-registry docs and ask's docs/man/ask.1 + completions/_ask — troupe
// has a single binary and a single registry, so this is the `ask` half only,
// renamed.
//
// It takes an optional man-page output-directory argument (default:
// "docs/man", relative to the current working directory — run it from the
// repo root, or via `make docs`); the completion script is always written to
// "completions/", relative to the current working directory. Output is
// deterministic: re-running docgen against an unchanged registry never
// changes the generated files (see internal/cli/man.go and
// internal/cli/zsh.go).
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/Townk/troupe/internal/cli"
)

func main() {
	outDir := "docs/man"
	if len(os.Args) > 1 {
		outDir = os.Args[1]
	}

	if err := run(outDir); err != nil {
		fmt.Fprintln(os.Stderr, "docgen:", err)
		os.Exit(1)
	}
}

func run(outDir string) error {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}

	if err := writePage(outDir, "troupe.1", cli.Man()); err != nil {
		return err
	}

	if err := writeCompletion("_troupe", cli.Zsh()); err != nil {
		return err
	}

	return nil
}

// writeCompletion writes a zsh completion script (content) to
// completions/<name>, relative to the current working directory.
func writeCompletion(name, content string) error {
	const compDir = "completions"
	if err := os.MkdirAll(compDir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(compDir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func writePage(outDir, name, content string) error {
	path := filepath.Join(outDir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
