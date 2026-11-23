// Command pilotb prints the main quantity of every trial of pilot b and the
// decision of docs/pilot-b-plan.md 8 (DR-104, G57): R against X and R
// against A on the token sums of stages 12 to 20 (13 to 20 when the trials
// merged pairs of stages, 8.4), with the same comparison
// on the time sums next to it (not used for the decision). Pilot b has no
// groups, so its values may be seen.
//
// Usage: pilotb <pilot-b runs dir>
package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"

	"github.com/Kuniwak/tdd-expt/harness/pilotb"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: pilotb <pilot-b runs dir>")
		os.Exit(2)
	}
	by, err := pilotb.ReadRuns(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	// The merged stages of docs/pilot-b-plan.md 8.4 count from stage 13.
	from := pilotb.FirstCounted
	for _, ts := range by {
		for _, t := range ts {
			if t.Merged {
				from = pilotb.FirstCountedMerged
			}
		}
	}
	fmt.Printf("style\ttok_%d_20\tminutes_%d_20\ttok_11_20\tminutes_11_20\ttruncated_at\tmissing\n", from, from)
	for _, name := range []string{"R", "X", "A"} {
		for _, t := range by[name] {
			fmt.Printf("%s\t%g\t%g\t%g\t%g\t%d\t%v\n", name, t.Tok, t.Time, t.Tok11, t.Time11, t.TruncatedStage, t.Missing)
		}
	}
	d := pilotb.Decide(by)
	out := map[string]any{
		"decision": decisionText(d.Differs),
		"tokens":   map[string]any{"R_vs_X": view(d.RX), "R_vs_A": view(d.RA)},
		"minutes": map[string]any{"R_vs_X": view(pilotb.Compare(by["R"], by["X"], pilotb.Minutes)),
			"R_vs_A": view(pilotb.Compare(by["R"], by["A"], pilotb.Minutes))},
		"note": "a truncated trial ranks above every completed one and enters the median at its lower bound, so the ratio is conservative; trials truncated at stage 11 rank highest, tied, and enter the median as infinite (DR-108 addendum 1): an infinite ratio is at or above the cap",
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(string(b))
}

// view makes a comparison printable as JSON, which has neither NaN nor
// infinity: an undefined median or ratio is null, an infinite one (stage-11
// truncations, DR-108 addendum 1) is "infinite".
func view(c pilotb.Comparison) map[string]any {
	num := func(x float64) any {
		if math.IsInf(x, 1) {
			return "infinite"
		}
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil
		}
		return x
	}
	return map[string]any{"medians": []any{num(c.Medians[0]), num(c.Medians[1])}, "ratio": num(c.Ratio),
		"apart": c.Apart, "differs": c.Differs, "n": c.N, "missing": c.Missing}
}

// decisionText is the decision of docs/pilot-b-plan.md 8 for the output.
func decisionText(differs bool) string {
	return map[bool]string{true: "the subject shows the styles apart in cost: go on to pilot a",
		false: "no difference seen: go on to pilot a with the same subject and report it as a limitation (DR-115 decision 3)"}[differs]
}
