// glyphs.go resolves a job's meta.json icon spec to the single rune drawn in
// the entry's icon column. Icons are named "glyph:<nf-name>" and resolved
// against the shared Nerd Font symbols database (built by the chezmoi
// symbols-db hook — see docs/specifications/troupe-design.md §6); any other
// spec (a "swatch:" color chip or an SVG reference — GUI-only forms this
// terminal widget can't draw), an absent spec, or a name the database
// doesn't recognize all fall back to a generic gear glyph.
package jobs

import (
	"database/sql"
	"os"
	"strings"

	_ "modernc.org/sqlite" // CGO-free sqlite driver, registered as "sqlite"
)

// gearGlyph is the fallback icon: unresolvable, absent, or a non-glyph spec.
const gearGlyph = '' // nf-fa-cog "gear/cog"

// IconResolver resolves one meta.json icon spec to a display rune. It is the
// seam jobs/render.go depends on: layout tests inject a map-backed fake
// (staticResolver) so they never need a real symbols database; the CLI wires
// up sqliteResolver against --symbols-db.
type IconResolver interface {
	Resolve(spec string) rune
}

// staticResolver is a map-backed IconResolver for tests: glyph name → rune,
// gearGlyph for anything unmapped or non-"glyph:" spec.
type staticResolver map[string]rune

// NewStaticResolver builds a map-backed IconResolver from glyph name → rune.
// Exported for tests outside this package (jobs/render_test.go and CLI
// tests) that need a resolver without a sqlite fixture.
func NewStaticResolver(names map[string]rune) IconResolver {
	return staticResolver(names)
}

func (m staticResolver) Resolve(spec string) rune {
	name, ok := strings.CutPrefix(spec, "glyph:")
	if !ok {
		return gearGlyph
	}
	if r, ok := m[name]; ok {
		return r
	}
	return gearGlyph
}

// sqliteResolver resolves against the Nerd Font symbols database (schema:
// `symbols(name TEXT, symbol TEXT)`, one row per glyph name), opened lazily
// (and only once — a missing/unreadable database is remembered as "always
// fall back", not retried every lookup) and cached per resolved name for the
// life of the resolver (one instance per `troupe jobs` run).
type sqliteResolver struct {
	path    string
	db      *sql.DB
	openErr error
	opened  bool
	cache   map[string]rune
}

// NewSQLiteResolver builds an IconResolver backed by the symbols database at
// path. The database is opened lazily on first glyph lookup (a --symbols-db
// pointing at a missing file, or one dropped by --measure's fast path, never
// costs an open); any open/query failure resolves every glyph to gearGlyph
// rather than erroring the widget.
func NewSQLiteResolver(path string) IconResolver {
	return &sqliteResolver{path: path, cache: make(map[string]rune)}
}

func (r *sqliteResolver) Resolve(spec string) rune {
	name, ok := strings.CutPrefix(spec, "glyph:")
	if !ok {
		return gearGlyph
	}
	if v, cached := r.cache[name]; cached {
		return v
	}
	v := r.lookup(name)
	r.cache[name] = v
	return v
}

func (r *sqliteResolver) lookup(name string) rune {
	db, err := r.open()
	if err != nil {
		return gearGlyph
	}
	var symbol string
	if err := db.QueryRow(`SELECT symbol FROM symbols WHERE name = ?`, name).Scan(&symbol); err != nil {
		return gearGlyph
	}
	rs := []rune(symbol)
	if len(rs) == 0 {
		return gearGlyph
	}
	return rs[0]
}

func (r *sqliteResolver) open() (*sql.DB, error) {
	if r.opened {
		return r.db, r.openErr
	}
	r.opened = true
	if _, err := os.Stat(r.path); err != nil {
		r.openErr = err
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+r.path+"?mode=ro")
	if err != nil {
		r.openErr = err
		return nil, err
	}
	r.db, r.openErr = db, nil
	return db, nil
}
