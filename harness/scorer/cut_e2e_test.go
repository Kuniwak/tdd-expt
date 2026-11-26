package scorer_test

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/sample"
	"github.com/Kuniwak/tdd-expt/harness/scorer"
	"github.com/Kuniwak/tdd-expt/harness/session"
	"github.com/Kuniwak/tdd-expt/harness/stage"
	"github.com/Kuniwak/tdd-expt/harness/trial"
)

// TestTrial_aCutPlanEndToEnd runs the last stages of a cut plan through the
// trial loop with the real oracles, samples drawn and stored in the plan,
// and the scoring server on a stand-in subject that accepts every input.
// The turns are stand-ins, and every scoring is passed on to the trial as a
// pass so that the trial goes through each stage of the plan once.
func TestTrial_aCutPlanEndToEnd(t *testing.T) {
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		t.Skip("starts the oracle and scoring servers")
	}
	dir, err := filepath.Abs("../oracle")
	if err != nil {
		t.Fatal(err)
	}
	servers, err := oracle.StartAll(dir, oracle.Runtime{Env: []string{"PATH=" + os.Getenv("PATH")}, Stderr: os.Stderr, Timeout: 30 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer servers.Close()
	asks := servers.Asks()
	p := startSubject(t, "all", 60*time.Second)

	for _, c := range []stage.Cut{stage.CutTypeScript, stage.CutTypeScriptAndJSDuck} {
		t.Run(c.String(), func(t *testing.T) {
			plan := stage.PlanOf(c)
			store := sample.Store{Dir: t.TempDir(), Plan: plan}
			first := plan.LastSyntax()
			var messages []string
			var scored []int
			results := map[int]protocol.Result{}
			samples := map[int][]sample.Case{}
			cfg := trial.Config{
				Plan: plan, Type: stage.TypeA, Pricing: cost.Model{Prices: cost.Opus55},
				Turn: func(_, msg string, _ time.Duration, _ float64, _ time.Duration) (session.Turn, error) {
					messages = append(messages, msg)
					return session.Turn{Completed: true, SessionID: "s"}, nil
				},
				Score: func(k int, scope protocol.Scope, n int) (protocol.Result, error) {
					key := sample.Key{Pair: 1001, Stage: k, N: n}
					st, err := store.Get(key, scope, asks)
					if err != nil {
						return protocol.Result{}, err
					}
					r, _, err := scorer.ScoreIn(plan, st.Cases, k, scope, protocol.CounterexampleLimit(k), key.PickRand(), p.Call, asks.Judge)
					scored, results[k], samples[k] = append(scored, k), r, st.Cases
					return protocol.Result{}, err
				},
				HookTime:     func() time.Duration { return 0 },
				Sleep:        func(time.Time) {},
				Pause:        func(d time.Duration) time.Duration { return d },
				Check:        func() error { return nil },
				Truncated:    func(int, cost.Cost, time.Duration, int) bool { return false },
				TimeLeft:     func(int, cost.Cost, time.Duration) time.Duration { return time.Hour },
				TokLeft:      func(int, cost.Cost) float64 { return 1e9 },
				FirstStage:   first,
				FirstMessage: plan.Request(stage.TypeA, first),
				LastStage:    plan.Last(),
				Scope:        protocol.ScopeOf,
				Log:          func(trial.Entry) error { return nil },
			}

			// execute
			sum, err := cfg.Run()

			// assert
			if err != nil {
				t.Fatal(err)
			}
			wantStages := plan.Stages()[plan.Position(first)-1:]
			if !reflect.DeepEqual(scored, wantStages) || sum.Outcome != trial.Completed || sum.Stage != plan.Last() {
				t.Fatalf("want the stages %v scored and completed, got %v and %+v", wantStages, scored, sum)
			}
			if messages[1] != plan.Request(stage.TypeA, stage.Mode) {
				t.Errorf("want the plan's request of the mode stage, got %q", messages[1])
			}
			modes := append([]requirement.Mode{requirement.ModeNone}, requirement.Modes(plan)...)
			for _, k := range wantStages[1:] {
				for _, cs := range samples[k] {
					if !slices.Contains(modes, cs.Mode) {
						t.Errorf("stage %d: sample input %q in mode %v", k, cs.Input, cs.Mode)
					}
				}
				ces := results[k].Counterexamples()
				if len(ces) == 0 {
					t.Fatalf("stage %d: want counterexamples for a subject accepting everything", k)
				}
				for _, ce := range ces {
					if ce.Outcome != protocol.RejectAccepted || !slices.Contains(modes, ce.Mode) {
						t.Errorf("stage %d: unexpected counterexample %+v", k, ce)
					}
					if use, generated := generator.Recognize(ce.Input); generated {
						for _, e := range use {
							if int(e) > plan.LastSyntax() {
								t.Errorf("stage %d: counterexample %q uses element %d", k, ce.Input, e)
							}
						}
					}
				}
			}
			if got := len(results[stage.Mode].Counterexamples()); got < 2 || got > protocol.ModeCounterexamples {
				t.Errorf("want several counterexamples at the mode stage, got %d", got)
			}
			if plan.Contains(stage.Deletion) {
				deleted := 0
				for _, cs := range samples[stage.Deletion] {
					if cs.Tree != nil && requirement.Deleted(cs.Tree.Use(), stage.Deletion) {
						deleted++
					}
				}
				if deleted == 0 {
					t.Error("want the deleted union in the deletion stage's sample")
				}
			}
		})
	}
}
