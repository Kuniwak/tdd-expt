// Command caps computes the main experiment's caps from the pilot
// (formal-plan.md 1.11) and calibrates their scale on the uncapped
// calibration trials (DR-092). It prints only pooled quantities.
// Usage: caps -pilot <runs dir> -calibration <runs dir> > caps.json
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
	flag.Parse()
	pt, err := perStage(*pilot)
	if err != nil {
		fail(err)
	}
	ct, err := perStage(*calibration)
	if err != nil {
		fail(err)
	}
	caps := cost.Calibrate(cost.PilotCaps(pt), ct)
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

// perStage reads the per-stage costs of every accepted trial of a runs directory.
func perStage(runs string) ([]map[int]cost.Cost, error) {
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
			out = append(out, s.Summary.PerStage)
		}
	}
	return out, nil
}
