// Command delta computes the pilot's TDD rates and deltas from the
// compliance.json of the first five (or, with -extended, ten) accepted pairs
// by pair number (formal-plan.md 2.5, DR-097, DR-099, assumption G33)
// and prints the decision. It reads only compliance, not costs.
// Usage: delta [-extended] <runs dir>
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Kuniwak/tdd-expt/harness/blind"
	"github.com/Kuniwak/tdd-expt/harness/compliance"
	"github.com/Kuniwak/tdd-expt/harness/dataset"
	"github.com/Kuniwak/tdd-expt/harness/layout"
)

func main() {
	extended := flag.Bool("extended", false, "pairs 6 to 10 have been added")
	flag.Parse()
	runs := flag.Arg(0)
	f, err := os.Open(filepath.Join(runs, "done.txt"))
	if err != nil {
		fail(err)
	}
	all, err := dataset.ReadDone(f)
	f.Close()
	if err != nil {
		fail(err)
	}
	n := 5
	if *extended {
		n = 10
	}
	accepted, err := dataset.FirstPairs(all, n)
	if err != nil {
		fail(err)
	}
	trials, err := readTrials(runs, accepted)
	if err != nil {
		fail(err)
	}
	report(os.Stdout, compliance.ComputeGate(trials), *extended)
}

// report prints the rates, the deltas, the unjudgeable share, its notes and
// the decision. A group whose every trial is unjudgeable has an undefined
// phi and so an undefined delta (DR-110, G77 1 (c)).
func report(w io.Writer, gate compliance.Gate, extended bool) {
	fmt.Fprintf(w, "judged T %d, C %d; unjudgeable T %d, C %d\n", gate.Judged["T"], gate.Judged["C"], gate.Unjudgeable["T"], gate.Unjudgeable["C"])
	rate := func(grp string, x float64) string {
		if gate.Judged[grp] == 0 {
			return "undefined"
		}
		return fmt.Sprintf("%.2f", x)
	}
	delta := func(x float64) string {
		if !gate.Defined() {
			return "undefined"
		}
		return fmt.Sprintf("%.2f", x)
	}
	fmt.Fprintf(w, "rho+: phi_T %s, phi_C %s, Delta %s\n", rate("T", gate.PhiTPlus), rate("C", gate.PhiCPlus), delta(gate.DeltaPlus))
	fmt.Fprintf(w, "rho-: phi_T %s, phi_C %s, Delta %s\n", rate("T", gate.PhiTMinus), rate("C", gate.PhiCMinus), delta(gate.DeltaMinus))
	fmt.Fprintf(w, "unjudgeable share: %.0f%%\n", 100*gate.UnjudgeableShare())
	if note := gate.LimitNote(); note != "" {
		fmt.Fprintln(w, "note:", note)
	}
	if !gate.Defined() {
		then := "extend to ten pairs"
		if extended {
			then = "do not proceed"
		}
		fmt.Fprintln(w, "note: every trial of a group is unjudgeable, so its phi is undefined (DR-110):", then)
	}
	fmt.Fprintln(w, "decision:", gate.Decide(extended))
}

// readTrials reads what the gate needs from the compliance.json of both
// trials of each pair.
func readTrials(runs string, accepted []dataset.Accepted) ([]compliance.TrialResult, error) {
	var trials []compliance.TrialResult
	for _, a := range accepted {
		ts, err := layout.Groups(layout.Attempt(runs, a.Pair, a.Attempt))
		if err != nil {
			return nil, err
		}
		for _, tr := range ts {
			g, rec := tr.Group, tr.Dir
			b, err := os.ReadFile(filepath.Join(rec, "compliance.json"))
			if err != nil {
				return nil, fmt.Errorf("run cmd/compliance first: %w", blind.Error(rec, err)) // blinding, G42
			}
			var c struct {
				Unjudgeable bool `json:"unjudgeable"`
				Plus        bool `json:"did_tdd_plus"`
				Minus       bool `json:"did_tdd_minus"`
			}
			if err := json.Unmarshal(b, &c); err != nil {
				return nil, blind.Error(rec, err)
			}
			trials = append(trials, compliance.TrialResult{Group: g, Unjudgeable: c.Unjudgeable, DidTDDPlus: c.Plus, DidTDDMinus: c.Minus})
		}
	}
	return trials, nil
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(2)
}
