package storage

import (
	"testing"
	"time"
)

func TestSnapshotRetention(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	var names []string
	for ts := now.Add(-40 * 24 * time.Hour); !ts.After(now); ts = ts.Add(10 * time.Minute) {
		names = append(names, snapshotPrefix+ts.Format("20060102T150405Z")+"-auto.db")
	}
	pruned := map[string]bool{}
	for _, p := range snapshotsToPrune(names, now) {
		pruned[p] = true
	}
	var kept []time.Time
	for _, n := range names {
		if !pruned[n] {
			ts, _ := snapshotTime(n)
			kept = append(kept, ts)
		}
	}
	for _, n := range names[len(names)-24:] {
		if pruned[n] {
			t.Fatalf("newest snapshot %s was pruned", n)
		}
	}
	hours := map[string]bool{}
	days := map[string]bool{}
	for _, ts := range kept {
		hours[ts.Format("2006010215")] = true
		days[ts.Format("20060102")] = true
		if now.Sub(ts) > 30*24*time.Hour {
			t.Fatalf("kept a snapshot older than 30 days: %s", ts)
		}
	}
	for h := now.Add(-47 * time.Hour); h.Before(now); h = h.Add(time.Hour) {
		if !hours[h.Format("2006010215")] {
			t.Fatalf("no snapshot kept for hour %s", h.Format("2006-01-02 15h"))
		}
	}
	for d := now.Add(-29 * 24 * time.Hour); d.Before(now); d = d.Add(24 * time.Hour) {
		if !days[d.Format("20060102")] {
			t.Fatalf("no snapshot kept for day %s", d.Format("2006-01-02"))
		}
	}
	if len(kept) > 24+48+30 {
		t.Fatalf("kept %d snapshots, expected at most %d", len(kept), 24+48+30)
	}
}
