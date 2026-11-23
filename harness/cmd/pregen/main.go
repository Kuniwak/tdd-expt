// Command pregen draws the samples of pairs in advance (memoization of
// sample.Draw, see sample.Store), so that scoring during the experiment asks
// the oracles only while shrinking counterexamples.
//
// Usage: pregen -dir <store> -first-pair 1 -last-pair 10 [-first-stage 1] -last-stage 5 -scorings 10 -phase pilot [-stage-plan <file>]
//
// With -stage-plan (stage.PlanFile, written by cmd/paircount), only the
// stages of the plan between -first-stage and -last-stage are drawn, in the
// plan; without it, every stage of the full plan.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/sample"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func main() {
	dir := flag.String("dir", "", "sample store directory")
	firstPair := flag.Uint64("first-pair", 1, "first pair")
	lastPair := flag.Uint64("last-pair", 1, "last pair")
	firstStage := flag.Int("first-stage", 1, "first stage")
	lastStage := flag.Int("last-stage", 5, "last stage")
	scorings := flag.Int("scorings", 10, "scorings per stage to draw")
	phase := flag.String("phase", "pilot", "pilot (stage 5 is a temporary milestone) or main")
	harness := flag.String("harness", ".", "harness module directory")
	planFile := flag.String("stage-plan", "", "the plan of stages to draw (stage-plan.txt of cmd/paircount; default: every stage)")
	flag.Parse()
	if *dir == "" {
		fmt.Fprintln(os.Stderr, "-dir is required")
		os.Exit(1)
	}
	plan, err := stage.LoadPlan(*planFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	draws, err := stagesIn(plan, *firstStage, *lastStage, *phase)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	abs, err := filepath.Abs(filepath.Join(*harness, "oracle"))
	if err != nil {
		panic(err)
	}
	servers, err := oracle.StartAll(abs, oracle.Runtime{Env: []string{"PATH=" + os.Getenv("PATH")}, Stderr: os.Stderr, Timeout: 30 * time.Second})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	defer servers.Close()
	store := sample.Store{Dir: *dir, Plan: plan}
	for p := *firstPair; p <= *lastPair; p++ {
		for _, d := range draws {
			k, scope := d.stage, d.scope
			for n := 0; n < *scorings; n++ {
				key := sample.Key{Pair: p, Stage: k, N: n}
				if st, ok, err := store.Load(key); err == nil && ok && st.Scope == scope {
					continue
				}
				st, err := store.Get(key, scope, servers.Asks())
				if err == nil {
					err = store.Save(key, st)
				}
				if err != nil {
					fmt.Fprintln(os.Stderr, err)
					os.Exit(2)
				}
			}
			fmt.Printf("pair %d stage %d: %d samples\n", p, k, *scorings)
		}
	}
}

// draw is a stage whose samples are drawn, and the scope they are drawn from.
type draw struct {
	stage int
	scope protocol.Scope
}

// stages returns the stages first..last with their scopes; the pilot scores
// stage 5 as a temporary milestone (DR-058).
func stages(first, last int, phase string) ([]draw, error) {
	return stagesIn(stage.Full, first, last, phase)
}

// stagesIn returns the stages of the plan from first to last, as stages does.
func stagesIn(p stage.Plan, first, last int, phase string) ([]draw, error) {
	if first < 1 || last < first || last > stage.Count {
		return nil, fmt.Errorf("pregen: want 1 <= -first-stage <= -last-stage <= %d, got %d and %d", stage.Count, first, last)
	}
	var out []draw
	for k := first; k <= last; k++ {
		if !p.Contains(k) {
			continue
		}
		scope := protocol.ScopeOf(k)
		if phase == "pilot" && k == 5 {
			scope = protocol.Milestone
		}
		out = append(out, draw{stage: k, scope: scope})
	}
	return out, nil
}
