package jobs

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

const (
	testGlyphGitBranch = '' // nf-oct-git_branch
	testGlyphSearch    = '' // nf-fa-search
)

func TestStaticResolver(t *testing.T) {
	r := NewStaticResolver(map[string]rune{"git-branch": testGlyphGitBranch, "search": testGlyphSearch})

	tests := []struct {
		name string
		spec string
		want rune
	}{
		{"resolves a mapped glyph", "glyph:git-branch", testGlyphGitBranch},
		{"resolves a second mapped glyph", "glyph:search", testGlyphSearch},
		{"unmapped glyph name falls back to gear", "glyph:does-not-exist", gearGlyph},
		{"empty spec falls back to gear", "", gearGlyph},
		{"swatch spec falls back to gear", "swatch:#ff0000", gearGlyph},
		{"svg spec falls back to gear", "svg:/path/to/icon.svg", gearGlyph},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := r.Resolve(tt.spec); got != tt.want {
				t.Errorf("Resolve(%q) = %q, want %q", tt.spec, got, tt.want)
			}
		})
	}
}

// TestSQLiteResolver is the ONE real-sqlite test: a temp db with the
// symbols(name, symbol) schema, exercising the real query path end to end.
func TestSQLiteResolver(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "symbols.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE symbols (name TEXT PRIMARY KEY, symbol TEXT NOT NULL)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO symbols (name, symbol) VALUES (?, ?)`, "git-branch", string(testGlyphGitBranch)); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	r := NewSQLiteResolver(dbPath)
	if got := r.Resolve("glyph:git-branch"); got != testGlyphGitBranch {
		t.Errorf("Resolve(glyph:git-branch) = %q, want %q", got, testGlyphGitBranch)
	}
	if got := r.Resolve("glyph:does-not-exist"); got != gearGlyph {
		t.Errorf("Resolve(unresolvable) = %q, want gear %q", got, gearGlyph)
	}
	if got := r.Resolve(""); got != gearGlyph {
		t.Errorf("Resolve(empty) = %q, want gear %q", got, gearGlyph)
	}

	// Cached: a second lookup of the same name must not error even if we
	// (hypothetically) yanked the db out from under it — exercised
	// indirectly by just calling it again and expecting the same answer.
	if got := r.Resolve("glyph:git-branch"); got != testGlyphGitBranch {
		t.Errorf("cached Resolve(glyph:git-branch) = %q, want %q", got, testGlyphGitBranch)
	}
}

func TestSQLiteResolverMissingDB(t *testing.T) {
	r := NewSQLiteResolver(filepath.Join(t.TempDir(), "does-not-exist.db"))
	if got := r.Resolve("glyph:anything"); got != gearGlyph {
		t.Errorf("Resolve with missing db = %q, want gear %q", got, gearGlyph)
	}
	// A second call must also gear-fallback without panicking (open failure
	// is remembered, not retried into a crash).
	if got := r.Resolve("glyph:anything-else"); got != gearGlyph {
		t.Errorf("second Resolve with missing db = %q, want gear %q", got, gearGlyph)
	}
}
