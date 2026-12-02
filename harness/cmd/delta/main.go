// Command delta computes the pilot's TDD rates and deltas from the
// compliance.json of the first five (or, with -extended, ten) accepted pairs
// by pair number (formal-plan.md 2.5, DR-097, DR-099, assumption G33)
// and prints the decision. It reads only compliance, not costs. A final
// decision is recorded once, with its date, in the runs directory's gate.json
// (DR-110 addendum 1).
// With -main it prints the rates of every accepted pair of a main experiment
// (2.5, 4.4), without a decision and without writing gate.json.
// Usage: delta [-extended | -main] <runs dir>
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/blind"
	"github.com/Kuniwak/tdd-expt/harness/compliance"
	"github.com/Kuniwak/tdd-expt/harness/dataset"
	"github.com/Kuniwak/tdd-expt/harness/layout"
)

func main() {
	extended := flag.Bool("extended", false, "pairs 6 to 10 have been added")
	mainExp := flag.Bool("main", false, "every accepted pair of a main experiment, without the pilot's decision")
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
	if *mainExp {
		n = len(all)
	}
	accepted, err := dataset.FirstPairs(all, n)
	if err != nil {
		fail(err)
	}
	trials, err := readTrials(runs, accepted)
	if err != nil {
		fail(err)
	}
	gate := compliance.ComputeGate(trials)
	if *mainExp {
		reportMain(os.Stdout, gate, n)
		return
	}
	report(os.Stdout, gate, *extended)
	note, err := recordDecision(runs, gate.Decide(*extended), *extended, time.Now())
	if err != nil {
		fail(err)
	}
	if note != "" {
		fmt.Println("note:", note)
	}
}

// recordDecision writes a final decision (to proceed or not) and its date to
// the runs directory's compliance.GateFile, unless one is there already: the
// first date is kept, so that running the command again later does not move
// the start of the main experiment, the day after it (DR-110 addendum 1).
// An extension to ten pairs is not recorded. It returns a note for the
// output, empty for an extension.
func recordDecision(runs string, d compliance.Decision, extended bool, now time.Time) (string, error) {
	if d == compliance.Extend {
		return "", nil
	}
	path := filepath.Join(runs, compliance.GateFile)
	if b, err := os.ReadFile(path); err == nil {
		var r compliance.GateRecord
		if err := json.Unmarshal(b, &r); err != nil {
			return "", fmt.Errorf("%s: %w", compliance.GateFile, err)
		}
		return fmt.Sprintf("the decision of %s in %s is kept (%s)", r.Date, compliance.GateFile, r.Decision), nil
	}
	pairs := 5
	if extended {
		pairs = 10
	}
	r := compliance.GateRecord{Date: now.Format("2006-01-02"), Decision: d, Pairs: pairs}
	b, err := json.Marshal(r)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
		return "", err
	}
	return fmt.Sprintf("recorded the decision of %s in %s", r.Date, compliance.GateFile), nil
}

// rates prints the judged trials, the rates and the deltas. A group whose
// every trial is unjudgeable has an undefined phi and so an undefined delta
// (DR-110, G77 1 (c)).
func rates(w io.Writer, gate compliance.Gate) {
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
}

// reportMain prints the rates of a main experiment and whether 4.4's proviso
// applies: phi_T at most 0.5 under rho+ or rho- (G37).
func reportMain(w io.Writer, gate compliance.Gate, pairs int) {
	fmt.Fprintf(w, "pairs %d\n", pairs)
	rates(w, gate)
	if gate.Judged["T"] > 0 && (gate.PhiTPlus <= 0.5 || gate.PhiTMinus <= 0.5) {
		fmt.Fprintln(w, "note: phi_T is at most 0.5 under rho+ or rho-: add the proviso of 4.4 to every sentence")
	}
}

// report prints the rates, the deltas, the unjudgeable share, its notes and
// the decision.
func report(w io.Writer, gate compliance.Gate, extended bool) {
	rates(w, gate)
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
