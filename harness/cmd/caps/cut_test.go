package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func TestWriteTableIn_shouldListTheStagesOfThePlanInTheOrderTheyRun(t *testing.T) {
	// setup: c^_k = k dollars and k seconds
	e := cost.Extrapolation{Slope: 1}
	c := cost.Caps{Tok: e, Time: e}
	var b strings.Builder

	// execute
	writeTableIn(&b, c, stage.PlanOf(stage.CutTypeScript))

	// assert: 34 stages; the mode stage, 33rd, has the milestone's 10 and
	// the mode stage's 3 times c^_33; the deletion stage, 34th, 10 times c^_34
	lines := strings.Split(strings.TrimSpace(b.String()), "\n")
	if len(lines) != 35 || lines[0] != "stage\ttok\ttime" {
		t.Fatalf("want a header and 34 stages, got %d lines", len(lines))
	}
	for i, want := range map[int]string{20: "20\t100\t100", 32: "32\t320\t320", 33: "33\t990\t990", 34: "34\t340\t340"} {
		if !closeRow(lines[i], want) {
			t.Errorf("line %d: want %q, got %q", i, want, lines[i])
		}
	}
}

// closeRow compares a row of numbers up to rounding.
func closeRow(got, want string) bool {
	g, w := strings.Split(got, "\t"), strings.Split(want, "\t")
	if len(g) != len(w) || g[0] != w[0] {
		return false
	}
	for i := 1; i < len(g); i++ {
		var a, b float64
		if _, err := fmt.Sscan(g[i], &a); err != nil {
			return false
		}
		if _, err := fmt.Sscan(w[i], &b); err != nil {
			return false
		}
		if a-b > 1e-6 || b-a > 1e-6 {
			return false
		}
	}
	return true
}
