package main

import (
	"reflect"
	"testing"
)

func TestRemeasureRows_shouldRemeasureOnlyUnobservedRowsWithKeptTests(t *testing.T) {
	// setup: stage 4 was not observed and its tests are kept; stage 7 was
	// observed with calls; stage 10 ran its tests but saw no calls, and
	// was measured again by the first pass; stage 19 was not observed but
	// has no kept tests; stage 28 was measured again by this pass already
	// (DR-136: once only).
	rows := []map[string]any{
		{"stage": 4.0, "coverage_observed": false, "branches_covered": 0.0, "calls": 0.0, "fragile_broken": 2.0, "reported_cost": 1.5},
		{"stage": 7.0, "coverage_observed": true, "calls": 4.0},
		{"stage": 10.0, "coverage_observed": true, "calls": 0.0, "remeasured": "DR-136"},
		{"stage": 19.0, "coverage_observed": false},
		{"stage": 28.0, "coverage_observed": false, "remeasured": remeasuredBy},
	}
	kept := map[int]string{4: "/kept/4", 7: "/kept/7", 10: "/kept/10", 28: "/kept/28"}
	var measured []int

	// execute
	n, err := remeasureRows(rows, func(k int) (string, bool) { w, ok := kept[k]; return w, ok },
		func(written string, k int, row map[string]any) error {
			measured = append(measured, k)
			row["coverage_observed"], row["branches_covered"], row["calls"], row["fragile_broken"] = true, 5, 3, 1
			return nil
		})

	// assert
	if err != nil || n != 2 || !reflect.DeepEqual(measured, []int{4, 10}) {
		t.Fatalf("want stages 4 and 10 measured again, got %v, %d (%v)", measured, n, err)
	}
	want := map[string]any{"stage": 4.0, "coverage_observed": true, "branches_covered": 5, "calls": 3,
		"fragile_broken": 1, "reported_cost": 1.5, "remeasured": remeasuredBy}
	if !reflect.DeepEqual(rows[0], want) {
		t.Errorf("want the measured fields replaced and the agent's kept, got %v", rows[0])
	}
	if rows[2]["remeasured"] != remeasuredBy || rows[1]["remeasured"] != nil || rows[3]["remeasured"] != nil {
		t.Errorf("want only the selected rows marked, got %v, %v, %v", rows[1], rows[2], rows[3])
	}
}
