package jobs

import (
	"os"
	"path/filepath"
	"testing"
)

func writeJobDir(t *testing.T, root, id, metaJSON, progress string, finished bool) {
	t.Helper()
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if metaJSON != "" {
		if err := os.WriteFile(filepath.Join(dir, "meta.json"), []byte(metaJSON), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if progress != "" {
		if err := os.WriteFile(filepath.Join(dir, "progress"), []byte(progress), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if finished {
		if err := os.WriteFile(filepath.Join(dir, "result"), []byte(`{}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestScan(t *testing.T) {
	root := t.TempDir()

	// Live job with a progress sidecar.
	writeJobDir(t, root, "20260815-120000-alpha",
		`{"title":"Sync repo","icon":"glyph:git-branch"}`,
		"1755123456 57.2 Tick 2 of 5",
		false)

	// Live job with no progress sidecar yet (fresh start).
	writeJobDir(t, root, "20260815-120001-bravo",
		`{"title":"Warm cache","icon":""}`,
		"",
		false)

	// Live job with an indeterminate (negative) percent.
	writeJobDir(t, root, "20260815-120002-charlie",
		`{"title":"Scanning","icon":"glyph:search"}`,
		"1755123500 -1 Looking for changes",
		false)

	// Finished job: has a result file, must be excluded.
	writeJobDir(t, root, "20260815-115000-done",
		`{"title":"Old job"}`,
		"1755123000 100 Done",
		true)

	// Not a job directory at all (no meta.json): must be excluded.
	if err := os.MkdirAll(filepath.Join(root, "not-a-job"), 0o755); err != nil {
		t.Fatal(err)
	}

	// A stray file at the root (not a directory): must be skipped, not error.
	if err := os.WriteFile(filepath.Join(root, "stray.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := Scan(root)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("len(got) = %d, want 3: %+v", len(got), got)
	}

	// sorted by ID.
	wantIDs := []string{"20260815-120000-alpha", "20260815-120001-bravo", "20260815-120002-charlie"}
	for i, id := range wantIDs {
		if got[i].ID != id {
			t.Errorf("got[%d].ID = %q, want %q", i, got[i].ID, id)
		}
	}

	alpha := got[0]
	if alpha.Title != "Sync repo" || alpha.Icon != "glyph:git-branch" {
		t.Errorf("alpha meta = %+v", alpha)
	}
	if alpha.Message != "Tick 2 of 5" || alpha.Percent != 57.2 || alpha.Updated != 1755123456 {
		t.Errorf("alpha progress = %+v", alpha)
	}

	bravo := got[1]
	if bravo.Title != "Warm cache" {
		t.Errorf("bravo.Title = %q", bravo.Title)
	}
	if bravo.Percent != -1 || bravo.Message != "" || bravo.Updated != 0 {
		t.Errorf("bravo defaults (no sidecar yet) = %+v", bravo)
	}

	charlie := got[2]
	if charlie.Percent != -1 || charlie.Message != "Looking for changes" {
		t.Errorf("charlie indeterminate = %+v", charlie)
	}
}

func TestScanMissingRoot(t *testing.T) {
	got, err := Scan(filepath.Join(t.TempDir(), "does-not-exist"))
	if err != nil {
		t.Fatalf("Scan on missing root: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("got %d jobs from a missing root, want 0", len(got))
	}
}

func TestScanMalformedMeta(t *testing.T) {
	root := t.TempDir()
	writeJobDir(t, root, "bad-meta", `not json`, "1 50 hi", false)

	got, err := Scan(root)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("len(got) = %d, want 1", len(got))
	}
	if got[0].ID != "bad-meta" || got[0].Title != "" {
		t.Errorf("got[0] = %+v, want empty Title (malformed meta.json tolerated)", got[0])
	}
	// The progress sidecar still parses even though meta.json didn't.
	if got[0].Percent != 50 || got[0].Message != "hi" {
		t.Errorf("got[0] progress = %+v", got[0])
	}
}

func TestParseProgress(t *testing.T) {
	tests := []struct {
		name      string
		line      string
		wantEpoch int64
		wantPct   float64
		wantMsg   string
		wantOK    bool
	}{
		{"basic", "1755123456 57.2 Tick 2 of 5", 1755123456, 57.2, "Tick 2 of 5", true},
		{"negative indeterminate", "1755123456 -1 Looking around", 1755123456, -1, "Looking around", true},
		{"no message", "1755123456 10", 1755123456, 10, "", true},
		{"trailing newline", "1755123456 10 hi\n", 1755123456, 10, "hi", true},
		{"message with spaces", "1 0 a b  c", 1, 0, "a b  c", true},
		{"empty", "", 0, 0, "", false},
		{"garbage epoch", "abc 10 hi", 0, 0, "", false},
		{"garbage pct", "1 abc hi", 0, 0, "", false},
		{"fractional zero", "1 0.0 starting", 1, 0.0, "starting", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			epoch, pct, msg, ok := parseProgress(tt.line)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if !ok {
				return
			}
			if epoch != tt.wantEpoch || pct != tt.wantPct || msg != tt.wantMsg {
				t.Errorf("got (%d, %v, %q), want (%d, %v, %q)", epoch, pct, msg, tt.wantEpoch, tt.wantPct, tt.wantMsg)
			}
		})
	}
}
