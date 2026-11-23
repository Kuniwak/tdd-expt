package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
)

// syntheticCaps are the caps of the check of the main experiment's path
// with a real agent before the freeze (pilot-runbook.md): stage 1 is capped
// at 100 dollars and 10 hours, far above what the pilot's stage 1 costs, and
// every later stage at less than a cent and a second, so that a trial of
// the main experiment is truncated at its first turn of stage 2. Its wait
// budget is stage 1's time cap.
func syntheticCaps() cost.Caps {
	return cost.Caps{
		Tok:    cost.Extrapolation{Intercept: math.Log(1e-6)},
		Time:   cost.Extrapolation{Intercept: math.Log(1e-3)},
		Scale:  1,
		Stage1: cost.Cost{Tok: 20, Time: 2 * time.Hour},
	}
}

// writeSynthetic writes the synthetic caps as caps.json.
func writeSynthetic(w io.Writer) {
	b, _ := json.MarshalIndent(syntheticCaps(), "", "  ")
	fmt.Fprintln(w, string(b))
}
