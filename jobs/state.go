// Package jobs implements the job-runner dashboard widget (`troupe jobs`):
// a read-only ~4Hz poll of a job-runner state directory rendered as a
// themed TUI list, with keyboard actions handed back to the caller (the
// chezmoi job-runner driver owns cancel/logs/re-launch — this widget only
// renders and reflects). See docs/specifications/troupe-design.md §6.
//
// state.go owns the state-dir scan: the chezmoi job-runner contract
// (home/dot_local/lib/job.zsh in the chezmoi silo) writes one directory per
// job under the state root, each holding a `meta.json` (identity: title,
// icon, ...), a `progress` sidecar (one line, rewritten atomically:
// "<epoch> <pct> <msg...>"), and — once finished — a `result` file. A job is
// "live" exactly when its directory has meta.json and no result.
package jobs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Job is one live job's current display state, as scanned from the state
// directory.
type Job struct {
	ID      string  // the state-dir entry name (job id)
	Title   string  // meta.json "title" — the msg-row fallback
	Icon    string  // meta.json "icon" — a glyph:<name> spec (or "")
	Message string  // latest progress sidecar message ("" until one arrives)
	Percent float64 // latest progress sidecar pct; negative = indeterminate
	Updated int64   // latest progress sidecar epoch (0 until one arrives)
}

// meta is the subset of meta.json this widget reads. Unknown fields are
// ignored by encoding/json, so the widget stays forward-compatible with the
// job-runner's own meta.json evolution.
type meta struct {
	Title string `json:"title"`
	Icon  string `json:"icon"`
}

// Scan reads root for live jobs (a subdirectory with meta.json and no
// result), parses each one's meta.json and progress sidecar, and returns the
// jobs sorted by ID. A job directory that fails to parse (malformed
// meta.json, unreadable progress) is still returned — best-effort, with
// whatever fields could be read — rather than dropped, so a single corrupt
// job never hides the rest of the dashboard. An unreadable root itself is a
// hard error.
func Scan(root string) ([]Job, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var jobs []Job
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		metaPath := filepath.Join(dir, "meta.json")
		if _, err := os.Stat(metaPath); err != nil {
			continue // no meta.json: not a job directory
		}
		if _, err := os.Stat(filepath.Join(dir, "result")); err == nil {
			continue // finished: not live
		}

		j := Job{ID: e.Name(), Percent: -1}
		if data, err := os.ReadFile(metaPath); err == nil {
			var m meta
			if json.Unmarshal(data, &m) == nil {
				j.Title, j.Icon = m.Title, m.Icon
			}
		}
		if data, err := os.ReadFile(filepath.Join(dir, "progress")); err == nil {
			epoch, pct, msg, ok := parseProgress(string(data))
			if ok {
				j.Updated, j.Percent, j.Message = epoch, pct, msg
			}
		}
		jobs = append(jobs, j)
	}

	sort.Slice(jobs, func(i, k int) bool { return jobs[i].ID < jobs[k].ID })
	return jobs, nil
}

// parseProgress parses one progress sidecar line: "<epoch> <pct> <msg...>".
// pct is a float (may be fractional or negative — negative means
// indeterminate). msg is everything after the second field, verbatim
// (including internal spaces), and may be empty. ok is false when the line
// doesn't even have the two leading numeric fields.
func parseProgress(line string) (epoch int64, pct float64, msg string, ok bool) {
	line = strings.TrimRight(line, "\n")
	fields := strings.SplitN(line, " ", 3)
	if len(fields) < 2 {
		return 0, 0, "", false
	}
	epoch, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return 0, 0, "", false
	}
	pct, err = strconv.ParseFloat(fields[1], 64)
	if err != nil {
		return 0, 0, "", false
	}
	if len(fields) == 3 {
		msg = fields[2]
	}
	return epoch, pct, msg, true
}
