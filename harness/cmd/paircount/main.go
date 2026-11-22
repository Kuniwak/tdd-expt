// Command paircount computes the main experiment's number of pairs |P|
// (formal-plan.md 3.4, assumptions G26, G29, G35) from the calibration pair,
// the caps, and the pilot's testability measurements. It prints only pooled
// quantities.
//
// Usage: paircount -calibration <runs dir> -caps caps.json -pilot <runs dir>
//
//	[-start YYYY-MM-DD] [-deadline 2026-12-21] [-f-days 3]
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/dataset"
	"github.com/Kuniwak/tdd-expt/harness/trial"
)

// measuredPoints is the number of testability measurements per trial assumed
// for |P|: the four ends of the schools (formal-plan.md 3.4, DR-023). Whether
// every stage can be measured is reported separately.
const measuredPoints = 4

func main() {
	calibration := flag.String("calibration", "", "calibration runs directory")
	capsFile := flag.String("caps", "", "caps.json from cmd/caps")
	pilot := flag.String("pilot", "", "pilot runs directory (testability.jsonl)")
	start := flag.String("start", time.Now().Format("2006-01-02"), "the main experiment's first day")
	deadline := flag.String("deadline", "2026-12-21", "the study's deadline: one month from its start on 2026-11-21 (G35)")
	fDays := flag.Float64("f-days", 3, "days kept for the testability measurement after the trials (G26)")
	flag.Parse()

	var caps cost.Caps
	b, err := os.ReadFile(*capsFile)
	check(err)
	check(json.Unmarshal(b, &caps))
	s, err := time.Parse("2006-01-02", *start)
	check(err)
	d, err := time.Parse("2006-01-02", *deadline)
	check(err)
	days := d.Sub(s).Hours()/24 - 3 - *fDays

	trials, hours, err := calibrationTrials(*calibration)
	check(err)
	calCost, capped, reached := 0.0, 0.0, 0.0
	for _, t := range trials {
		for _, c := range t {
			calCost += c.Tok
		}
		capped += cost.CappedTrialCost(caps, t)
		reached += float64(stagesUnderCaps(caps, t))
	}
	used, err := sevenDayUse(*calibration)
	check(err)
	perDollar := used / calCost
	f5, err := meanTestabilityCost(*pilot)
	check(err)
	u := perDollar * (capped + 2*measuredPoints*f5)
	res := cost.PairCount(cost.PairCountInput{Days: days, PairHours: hours, PairUtilization: u})
	uAll := perDollar * (capped + reached/float64(len(trials))*2*f5)

	out := map[string]any{
		"days_D": days, "pair_hours_W": hours,
		"calibration_pair_cost": calCost, "seven_day_use_of_calibration_pair": used,
		"capped_pair_cost": capped, "testability_cost_per_measurement": f5,
		"pair_utilization_u": u, "wall_clock_bound": res.WallClock, "window_bound": res.Window, "pairs": res.Pairs,
		"testability_every_stage_fits": float64(res.Pairs)*uAll <= days/7,
	}
	switch {
	case res.Pairs < 8:
		out["decision"] = "fewer than 8 pairs: consider a plan upgrade, then cutting stages; without either, no main experiment (plan 3.4, G35)"
	case res.Pairs < 10:
		out["decision"] = "fewer than 10 trials per group: ask the owner about a plan upgrade before cutting stages (plan 3.4, G35)"
	default:
		out["decision"] = "run the main experiment with this many pairs"
	}
	j, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(j))
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

// calibrationTrials returns the per-stage costs of the calibration trials
// and W, the wall-clock hours of the longer trial (from the record's start,
// probe.json, to its end, summary.json).
func calibrationTrials(runs string) ([]map[int]cost.Cost, float64, error) {
	f, err := os.Open(filepath.Join(runs, "done.txt"))
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	acc, err := dataset.ReadDone(f)
	if err != nil {
		return nil, 0, err
	}
	var trials []map[int]cost.Cost
	hours := 0.0
	for _, a := range acc {
		for _, g := range []string{"T", "C"} {
			dir := filepath.Join(runs, "pair"+a.Pair, a.Attempt, g)
			b, err := os.ReadFile(filepath.Join(dir, "summary.json"))
			if err != nil {
				return nil, 0, err
			}
			var s struct {
				Summary trial.Summary `json:"summary"`
			}
			if err := json.Unmarshal(b, &s); err != nil {
				return nil, 0, err
			}
			trials = append(trials, s.Summary.PerStage)
			p, err1 := os.Stat(filepath.Join(dir, "probe.json"))
			e, err2 := os.Stat(filepath.Join(dir, "summary.json"))
			if err1 != nil || err2 != nil {
				return nil, 0, fmt.Errorf("%s: no probe.json or summary.json", dir)
			}
			hours = math.Max(hours, e.ModTime().Sub(p.ModTime()).Hours())
		}
	}
	return trials, hours, nil
}

// stagesUnderCaps counts the stages a trial would finish or stop at under
// the caps.
func stagesUnderCaps(c cost.Caps, perStage map[int]cost.Cost) int {
	n := 0
	for k := 1; k <= len(perStage)+1; k++ {
		spent, ok := perStage[k]
		if !ok {
			break
		}
		n++
		if c.Reached(k, spent) {
			break
		}
	}
	return n
}

// sevenDayUse returns how much of the seven-day window the calibration pair
// used: the rise of unifiedWindows.seven_day.utilization over the rate-limit
// events of both trials within one window. It includes any other use of the
// account at the time, so it errs toward fewer pairs.
func sevenDayUse(runs string) (float64, error) {
	files, _ := filepath.Glob(filepath.Join(runs, "pair*", "attempt*", "?", "transcript.jsonl"))
	lo, hi := map[int64]float64{}, map[int64]float64{}
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			return 0, err
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 1<<28)
		for sc.Scan() {
			var e struct {
				Type string `json:"type"`
				Info struct {
					Windows struct {
						SevenDay *struct {
							Utilization float64 `json:"utilization"`
							ResetsAt    int64   `json:"resetsAt"`
						} `json:"seven_day"`
					} `json:"unifiedWindows"`
				} `json:"rate_limit_info"`
			}
			if json.Unmarshal(sc.Bytes(), &e) != nil || e.Type != "rate_limit_event" || e.Info.Windows.SevenDay == nil {
				continue
			}
			w := e.Info.Windows.SevenDay
			if v, ok := lo[w.ResetsAt]; !ok || w.Utilization < v {
				lo[w.ResetsAt] = w.Utilization
			}
			hi[w.ResetsAt] = math.Max(hi[w.ResetsAt], w.Utilization)
		}
		f.Close()
	}
	used := 0.0
	for r := range lo {
		used += hi[r] - lo[r]
	}
	if used <= 0 {
		return 0, fmt.Errorf("no seven-day utilization in the calibration transcripts")
	}
	return used, nil
}

// meanTestabilityCost returns the mean reported cost of one testability
// measurement over the accepted pilot trials, pooled.
func meanTestabilityCost(runs string) (float64, error) {
	f, err := os.Open(filepath.Join(runs, "done.txt"))
	if err != nil {
		return 0, err
	}
	defer f.Close()
	acc, err := dataset.ReadDone(f)
	if err != nil {
		return 0, err
	}
	sum, n := 0.0, 0
	for _, a := range acc {
		for _, g := range []string{"T", "C"} {
			tf, err := os.Open(filepath.Join(runs, "pair"+a.Pair, a.Attempt, g, "testability.jsonl"))
			if err != nil {
				continue
			}
			sc := bufio.NewScanner(tf)
			for sc.Scan() {
				var r struct {
					Cost float64 `json:"reported_cost"`
				}
				if json.Unmarshal(sc.Bytes(), &r) == nil {
					sum += r.Cost
					n++
				}
			}
			tf.Close()
		}
	}
	if n == 0 {
		return 0, fmt.Errorf("no testability measurements in %s; run cmd/testability first", runs)
	}
	return sum / float64(n), nil
}
