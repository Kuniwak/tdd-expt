// Command caps computes the main experiment's caps from the pilot
// (formal-plan.md 1.11) and calibrates their scale on the uncapped
// calibration trials (DR-092). It prints only pooled quantities.
// Usage: caps -pilot <runs dir> -calibration <runs dir> [-last-stage N] > caps.json
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/dataset"
	"github.com/Kuniwak/tdd-expt/harness/trial"
)

func main() {
	pilot := flag.String("pilot", "", "pilot runs directory")
	calibration := flag.String("calibration", "", "calibration runs directory")
	lastStage := flag.Int("last-stage", 0, "last stage of the main experiment when stages are cut (plan 3.4, G35); 0 for every stage")
	flag.Parse()
	pt, err := perStage(*pilot, func(s trial.Summary) map[int]cost.Cost { return s.PerStage })
	if err != nil {
		fail(err)
	}
	ct, err := perStage(*calibration, calibrationStages)
	if err != nil {
		fail(err)
	}
	caps := cost.Calibrate(cost.PilotCaps(pt), ct)
	caps.LastStage = *lastStage
	for _, s := range []float64{1, 2, 4, 8} {
		c := caps
		c.Scale = s
		fmt.Fprintf(os.Stderr, "scale %g: %.0f%% of %d calibration trials truncated\n", s, 100*cost.TruncationRate(c, ct), len(ct))
	}
	b, _ := json.MarshalIndent(caps, "", "  ")
	fmt.Println(string(b))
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
		for _, g := range []string{"T", "C"} {
			b, err := os.ReadFile(filepath.Join(runs, "pair"+a.Pair, a.Attempt, g, "summary.json"))
			if err != nil {
				return nil, err
			}
			var s struct {
				Summary trial.Summary `json:"summary"`
			}
			if err := json.Unmarshal(b, &s); err != nil {
				return nil, err
			}
			out = append(out, stages(s.Summary))
		}
	}
	return out, nil
}
