package main

import (
	"reflect"
	"testing"
)

func TestRemeasureRows_shouldRemeasureOnlyUnobservedRowsWithKeptTests(t *testing.T) {
	// setup: stage 19 was not observed and its tests are kept; stage 28 was
	// observed; stage 32 was not observed but has no kept tests; stage 41
	// was remeasured before (DR-136: once only).
	rows := []map[string]any{
		{"stage": 19.0, "coverage_observed": false, "branches_covered": 0.0, "calls": 0.0, "fragile_broken": 2.0, "fragile_passing": 10.0, "reported_cost": 1.5},
		{"stage": 28.0, "coverage_observed": true, "branches_covered": 7.0},
		{"stage": 32.0, "coverage_observed": false},
		{"stage": 41.0, "coverage_observed": false, "remeasured": "DR-136"},
	}
	kept := map[int]string{19: "/kept/19", 41: "/kept/41"}
	var measured []int

	// execute
	n, err := remeasureRows(rows, func(k int) (string, bool) { w, ok := kept[k]; return w, ok },
		func(written string, k int, row map[string]any) error {
			measured = append(measured, k)
			row["coverage_observed"], row["branches_covered"], row["calls"] = true, 5, 3
			return nil
		})

	// assert
	if err != nil || n != 1 || !reflect.DeepEqual(measured, []int{19}) {
		t.Fatalf("want stage 19 remeasured only, got %v, %d (%v)", measured, n, err)
	}
	want := map[string]any{"stage": 19.0, "coverage_observed": true, "branches_covered": 5, "calls": 3,
		"fragile_broken": 2.0, "fragile_passing": 10.0, "reported_cost": 1.5, "remeasured": "DR-136"}
	if !reflect.DeepEqual(rows[0], want) {
		t.Errorf("want the measured fields replaced and the others kept, got %v", rows[0])
	}
	if rows[2]["remeasured"] != nil || rows[1]["remeasured"] != nil {
		t.Errorf("want the other rows unchanged, got %v, %v", rows[1], rows[2])
	}
}
