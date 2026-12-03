// Command caps computes the main experiment's caps from the pilot
// (formal-plan.md 1.11) and calibrates their scale on the uncapped
// calibration trials (DR-092). It prints only pooled quantities.
//
//	caps -pilot <runs dir> -calibration <runs dir> > caps.json
//	caps -pilot ... -calibration ... -human-minutes h [-table] > caps-h.json
//	caps -caps caps.json -table [-n 43 | -stage-plan stage-plan.txt] > caps.tsv
//	caps -synthetic > caps.json
//
// -human-minutes computes the caps B^h_k of the time with the person's time,
// c^h = c^time + h f_r(k), from the pilot and the calibration by the same
// rule (formal-plan.md 2.6, assumption G72). -table prints the caps of
// stages 1..n (dollars and seconds) instead of the JSON, for
// analysis/secondary.R; with -caps it reads caps already computed. With
// -stage-plan (after a cut of formal-plan.md 3.4) the table lists the
// plan's stages numbered in the order they run, the k of the analysis, with
// the caps the trials of the plan run under (cost.Caps.Plan). -synthetic
// prints caps that stop a trial at the token cap in its first turn of stage
// 2, for the check of the main experiment's path with a real agent before
// the freeze.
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
	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/dataset"
	"github.com/Kuniwak/tdd-expt/harness/layout"
	"github.com/Kuniwak/tdd-expt/harness/stage"
	"github.com/Kuniwak/tdd-expt/harness/trial"
)

func main() {
	pilot := flag.String("pilot", "", "pilot runs directory")
	calibration := flag.String("calibration", "", "calibration runs directory")
	human := flag.Float64("human-minutes", 0, "h: minutes of the person's time per send-back added to the time (formal-plan.md 2.6)")
	scale := flag.Float64("scale", 0, "the scale of the caps instead of the calibrated one: the scale the experiment ran with (DR-122, DR-132, G169)")
	table := flag.Bool("table", false, "print the caps of stages 1..n as TSV instead of JSON")
	capsFile := flag.String("caps", "", "with -table: caps.json to print instead of computing the caps")
	n := flag.Int("n", stage.Count, "with -table: the last stage")
	planFile := flag.String("stage-plan", "", "with -table: the plan of stages (stage-plan.txt of cmd/paircount) instead of -n")
	synthetic := flag.Bool("synthetic", false, "print synthetic caps instead, for the check of the main experiment's path before the freeze (pilot-runbook.md): stage 1 at 100 dollars and 10 hours, every later stage at a thousandth of a cent and an hour or more, so that a trial is stopped at the token cap in its first turn of stage 2. Takes no other flag")
	flag.Parse()
	if *synthetic {
		if flag.NFlag() != 1 || flag.NArg() != 0 {
			fail(fmt.Errorf("-synthetic takes no other flag or argument"))
		}
		writeSynthetic(os.Stdout)
		return
	}
	var caps cost.Caps
	if *capsFile != "" {
		b, err := os.ReadFile(*capsFile)
		if err != nil {
			fail(err)
		}
		if err := json.Unmarshal(b, &caps); err != nil {
			fail(err)
		}
	} else {
		h := time.Duration(*human * float64(time.Minute))
		pt, err := perStage(*pilot, withHumanTime(func(s trial.Summary) map[int]cost.Cost { return s.PerStage }, h))
		if err != nil {
			fail(err)
		}
		ct, err := perStage(*calibration, withHumanTime(calibrationStages, h))
		if err != nil {
			fail(err)
		}
		caps = cost.Calibrate(cost.PilotCaps(pt), ct)
		for _, s := range []float64{1, 2, 4, 8} {
			c := caps
			c.Scale = s
			fmt.Fprintf(os.Stderr, "scale %g: %.0f%% of %d calibration trials truncated\n", s, 100*cost.TruncationRate(c, ct), len(ct))
		}
	}
	caps = withScale(caps, *scale)
	if *table && *planFile != "" {
		if *n != stage.Count {
			fail(fmt.Errorf("give -n or -stage-plan, not both"))
		}
		plan, err := stage.LoadPlan(*planFile)
		if err != nil {
			fail(err)
		}
		writeTableIn(os.Stdout, caps, plan)
		return
	}
	if *table {
		writeTable(os.Stdout, caps, *n)
		return
	}
	b, _ := json.MarshalIndent(caps, "", "  ")
	fmt.Println(string(b))
}

// withScale returns the caps at scale s, or as they are when s is 0.
func withScale(c cost.Caps, s float64) cost.Caps {
	if s > 0 {
		c.Scale = s
	}
	return c
}

// withHumanTime adds h per send-back to the time of the stages selected
// (cost.HumanTime); h = 0 leaves them as they are.
func withHumanTime(stages func(trial.Summary) map[int]cost.Cost, h time.Duration) func(trial.Summary) map[int]cost.Cost {
	return func(s trial.Summary) map[int]cost.Cost { return cost.HumanTime(stages(s), s.SendBacks, h) }
}

// writeTable writes B^tok_k (dollars) and B^time_k (seconds) of stages 1..n.
func writeTable(w io.Writer, c cost.Caps, n int) {
	fmt.Fprintln(w, "stage\ttok\ttime")
	for k := 1; k <= n; k++ {
		fmt.Fprintf(w, "%d\t%.17g\t%.17g\n", k, c.TokCap(k), c.TimeCap(k).Seconds())
	}
}

// writeTableIn writes B^tok_k (dollars) and B^time_k (seconds) of the
// plan's stages, each numbered by its position in the plan.
func writeTableIn(w io.Writer, c cost.Caps, p stage.Plan) {
	c.Plan = p
	fmt.Fprintln(w, "stage\ttok\ttime")
	for _, k := range p.Stages() {
		fmt.Fprintf(w, "%d\t%.17g\t%.17g\n", p.Position(k), c.TokCap(k), c.TimeCap(k).Seconds())
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(2)
}

// calibrationStages returns the stages of a calibration trial that enter the
// predicted truncation rate: a stage the trial was stopped at by the pilot's
// limits (100 send-backs or the run time), which the main experiment does not
// have, is unfinished, and its cost is only a lower bound (assumption G34).
func calibrationStages(s trial.Summary) map[int]cost.Cost {
	out := map[int]cost.Cost{}
	for k, c := range s.PerStage {
		if s.Outcome == trial.TruncatedAt && k == s.Stage {
			continue
		}
		out[k] = c
	}
	return out
}

// perStage reads the per-stage costs of every accepted trial of a runs
// directory, as stages selects them.
func perStage(runs string, stages func(trial.Summary) map[int]cost.Cost) ([]map[int]cost.Cost, error) {
	f, err := os.Open(filepath.Join(runs, "done.txt"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	acc, err := dataset.ReadDone(f)
	if err != nil {
		return nil, err
	}
	var out []map[int]cost.Cost
	for _, a := range acc {
		recs, err := layout.Records(layout.Attempt(runs, a.Pair, a.Attempt))
		if err != nil {
			return nil, err
		}
		for _, rec := range recs {
			b, err := os.ReadFile(filepath.Join(rec, "summary.json"))
			if err != nil {
				return nil, blind.Error(rec, err) // blinding, G42
			}
			var s struct {
				Summary trial.Summary `json:"summary"`
			}
			if err := json.Unmarshal(b, &s); err != nil {
				return nil, blind.Error(rec, err)
			}
			out = append(out, stages(s.Summary))
		}
	}
	return out, nil
}
