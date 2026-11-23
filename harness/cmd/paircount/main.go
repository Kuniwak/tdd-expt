// Command paircount computes the main experiment's number of pairs |P|
// (formal-plan.md 3.4, assumptions G26, G29, G35) from the calibration pair,
// the caps, and the pilot's testability measurements. It prints only pooled
// quantities.
//
// Usage: paircount -calibration <runs dir> -caps caps.json -pilot <runs dir>
//
//	[-write-stage-plan runs/main/stage-plan.txt] [-start YYYY-MM-DD] [-deadline 2026-12-21] [-f-days 3] [-resets 1] [-window-scale 2] [-five-hour-window]
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/blind"
	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/dataset"
	"github.com/Kuniwak/tdd-expt/harness/layout"
	"github.com/Kuniwak/tdd-expt/harness/stage"
	"github.com/Kuniwak/tdd-expt/harness/trial"
)

// measuredPoints is the number of testability measurements per trial assumed
// for |P|: the ends of the schools the cut leaves, four with every stage
// (formal-plan.md 3.4, DR-023, G79). Whether every stage can be measured is
// reported separately.
func measuredPoints(c stage.Cut) int {
	return len(stage.PlanOf(c).Dialects())
}

func main() {
	calibration := flag.String("calibration", "", "calibration runs directory")
	capsFile := flag.String("caps", "", "caps.json from cmd/caps")
	pilot := flag.String("pilot", "", "pilot runs directory (testability.jsonl)")
	start := flag.String("start", "", "the main experiment's first day; by default, and fixed, the day after the pilot's decision in <pilot>/gate.json (DR-110 addendum 1)")
	deadline := flag.String("deadline", fixedValues["deadline"], "the study's deadline: one month from its start on 2026-11-21 (G35)")
	fDays := flag.Float64("f-days", 3, "days kept for the testability measurement after the trials (G26)")
	resets := flag.Float64("resets", 1, "resets of the seven-day window still available to the main experiment (DR-108: one in the study); used only for pairs_with_reset, the reserve below 10 pairs")
	fiveHour := flag.Bool("five-hour-window", defaultFiveHourWindow, "the account has a five-hour window: W keeps the calibration pair's usage-limit waits (the old estimate of G29). DR-108 found none, so by default the waits are left out of W")
	windowScale := flag.Float64("window-scale", defaultWindowScale, "the current plan's seven-day window over the one at calibration (the calibration ran on the Max plan; DR-108 moved to Ultra). 1 assumes no larger window and undercounts pairs")
	planOut := flag.String("write-stage-plan", "", "write the plan of stages of the decision to this file (stage-plan.txt) for pregen, pairs.sh, runtrial and the analysis")
	deadlineTest := flag.Bool("deadline-test", false, "the deadline test of the pilot b (docs/pilot-b-plan.md 8.4): from the calibration alone, uncapped and with the testability measurement at its limits, whether the remaking of the subject, the pilot a and 10 pairs fit; -start is today, the day of the decision of the pilot b, and the main experiment starts remakeDays later. Takes no -caps, -pilot or -write-stage-plan")
	flag.Parse()

	// The command of plan 3.4 is fixed (DR-110, the addendum after the
	// second audit, 1): the start is the day after the pilot's decision and
	// the other values are the defaults. Other values are warned about and
	// must be recorded with their reason in docs/freeze.md.
	var fixedStart string
	var err error
	if *deadlineTest {
		if *capsFile != "" || *pilot != "" || *planOut != "" {
			check(fmt.Errorf("-deadline-test takes no -caps, -pilot or -write-stage-plan"))
		}
		fixedStart = time.Now().Format("2006-01-02")
	} else {
		fixedStart, err = startFromGate(*pilot)
		check(err)
	}
	if *start == "" {
		*start = fixedStart
	}
	set := map[string]string{}
	flag.Visit(func(f *flag.Flag) { set[f.Name] = f.Value.String() })
	devs := deviations(set, fixedStart)
	for _, d := range devs {
		fmt.Fprintf(os.Stderr, "warning: %s differs from the fixed command of plan 3.4; record this command and the reason in docs/freeze.md (DR-110 addendum 1)\n", d)
	}

	mainStart := *start
	caps := noCaps()
	if *deadlineTest {
		mainStart, err = mainStartAfterRemaking(*start)
		check(err)
	} else {
		caps = cost.Caps{}
		b, err := os.ReadFile(*capsFile)
		check(err)
		check(json.Unmarshal(b, &caps))
	}
	s, err := time.Parse("2006-01-02", mainStart)
	check(err)
	d, err := time.Parse("2006-01-02", *deadline)
	check(err)
	days := d.Sub(s).Hours()/24 - 3 - *fDays

	trials, hours, err := calibrationTrials(*calibration, *fiveHour)
	check(err)
	used, err := sevenDayUse(*calibration)
	check(err)
	calCost := 0.0
	for _, t := range trials {
		for _, c := range t {
			calCost += c.Tok
		}
	}
	perDollar := utilizationPerDollar(used, calCost, *windowScale)
	f5, f5Hours := testabilityBound()
	if !*deadlineTest {
		f5, f5Hours, err = testabilityMeans(*pilot)
		check(err)
	}

	var cuts []map[string]any
	for _, cut := range estimatedCuts {
		est := estimate(caps, trials, cut)
		capped, reached, keptTime, allTime := est.capped, est.reached, est.keptTime, est.allTime
		// W shrinks with the time cost of the stages the cut removes.
		w := hours * keptTime / allTime
		u := perDollar * (capped + 2*float64(measuredPoints(cut))*f5)
		// The target |P| leaves the reset out; the count with the reset is
		// shown beside it, the reserve below 10 pairs (DR-108, the
		// decisions after the independent audit, 1).
		res := cost.PairCount(cost.PairCountInput{Days: days, PairHours: w, PairUtilization: u})
		withReset := cost.PairCount(cost.PairCountInput{Days: days, PairHours: w, PairUtilization: u, ExtraWindows: *resets})
		// Testability at every stage (formal-plan.md 3.4, G26, G38): only if
		// both its usage fits the window with the trials and its measuring
		// time fits the F days.
		stages := reached / float64(len(trials))
		everyStage := func(pairs int, windows float64) bool {
			usageFits := float64(pairs)*perDollar*(capped+2*stages*f5) <= days/7+windows
			timeFits := float64(pairs)*2*stages*f5Hours <= *fDays*24
			return usageFits && timeFits
		}
		cuts = append(cuts, map[string]any{
			"cut": cut.String(), "pair_hours_W": w, "capped_pair_cost": capped, "pair_utilization_u": u,
			"wall_clock_bound": res.WallClock, "window_bound": res.Window, "pairs": res.Pairs,
			"testability_every_stage": everyStage(res.Pairs, 0),
			"window_bound_with_reset": withReset.Window, "pairs_with_reset": withReset.Pairs,
			"testability_every_stage_with_reset": everyStage(withReset.Pairs, *resets),
		})
	}
	if *deadlineTest {
		fits := fitsTenPairs(cuts)
		verdict := "the remaking, the pilot a and at least 10 pairs do not fit before the deadline: go on to the pilot a with the current subject and report it as a limitation (pilot-b-plan.md 8.4)"
		if fits {
			verdict = "the remaking, the pilot a and at least 10 pairs fit before the deadline: try the stronger subject (pilot-b-plan.md 8.4)"
		}
		out := map[string]any{
			"command": strings.Join(os.Args[1:], " "), "deviations": devs, "decided": *start, "remake_and_pilot_a_days": remakeDays, "main_start": mainStart,
			"days_D": days, "resets": *resets, "window_scale": *windowScale, "calibration_pair_cost": calCost, "seven_day_use_of_calibration_pair": used,
			"testability_cost_per_measurement": f5, "testability_hours_per_measurement": f5Hours,
			"cuts": cuts, "fits_10_pairs": fits, "deadline_test": verdict,
		}
		j, _ := json.MarshalIndent(out, "", "  ")
		fmt.Println(string(j))
		return
	}
	msg, chosen := decision(cuts)
	if *planOut != "" {
		check(writeStagePlan(*planOut, chosen))
	}
	out := map[string]any{
		"command": strings.Join(os.Args[1:], " "), "start": *start, "deviations": devs,
		"days_D": days, "resets": *resets, "window_scale": *windowScale, "five_hour_window": *fiveHour, "calibration_pair_cost": calCost, "seven_day_use_of_calibration_pair": used,
		"testability_cost_per_measurement": f5, "testability_hours_per_measurement": f5Hours,
		"cuts": cuts, "decision": msg,
	}
	j, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(j))
}

// defaultWindowScale is the Ultra plan's seven-day window over the Max
// plan's: the pricing page gives Ultra "10x Pro usage every week" and Max
// "5x Pro usage every 5 hours and every week" (DR-108 addendum 5, G69).
const defaultWindowScale = 2

// defaultFiveHourWindow is false: the account has no five-hour window (DR-108,
// the continuation of addendum 5; G69), so the pairs are bounded by the
// seven-day window and the wall clock without usage-limit waits.
const defaultFiveHourWindow = false

// pairHours is a calibration trial's contribution to W: its span from the
// probe to the summary, less the usage-limit waits unless the account has a
// five-hour window, whose waits the main experiment would meet again.
func pairHours(span, waits time.Duration, fiveHour bool) float64 {
	if fiveHour {
		return span.Hours()
	}
	return (span - waits).Hours()
}

// usageWaits sums the usage-limit waits of the turns in turns.jsonl.
func usageWaits(path string) (time.Duration, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	var total time.Duration
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<28)
	for sc.Scan() {
		var e struct{ UsageWait time.Duration }
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return 0, err
		}
		total += e.UsageWait
	}
	return total, sc.Err()
}

// utilizationPerDollar is the share of the seven-day window one dollar of
// trials uses: the calibration pair's share over its cost, converted to the
// current plan's window by the window scale (G69).
func utilizationPerDollar(used, calCost, windowScale float64) float64 {
	return used / calCost / windowScale
}

// decide applies formal-plan.md 3.4 and G35 to the pair counts of the cuts
// (DR-108, the decisions after the independent audit, 1 and 2). The target
// |P| leaves the reset of the seven-day window out ("pairs"); below 10
// pairs the reset is used first ("pairs_with_reset"), and only then are
// stages cut, the first cut reaching 10 pairs, or else every stage if it
// reaches 8, or else the first cut reaching 8. The deadline is not
// extended, and there is no plan above Ultra to ask about.
func decide(cuts []map[string]any) string {
	msg, _ := decision(cuts)
	return msg
}

// decision returns decide's message and the index of the chosen cut in
// cuts, or -1 for no main experiment.
func decision(cuts []map[string]any) (string, int) {
	full := cuts[0]
	if n := full["pairs"].(int); n >= 10 {
		return fmt.Sprintf("run every stage with %d pairs (plan 3.4)", n), 0
	}
	const reset = "fewer than 10 pairs without the reset: use the reset of the seven-day window; "
	if n := full["pairs_with_reset"].(int); n >= 10 {
		return reset + fmt.Sprintf("run every stage with %d pairs (plan 3.4, G35)", n), 0
	}
	for i, c := range cuts[1:] {
		if n := c["pairs_with_reset"].(int); n >= 10 {
			return reset + fmt.Sprintf("still fewer than 10: take cut %q with %d pairs (plan 3.4, G35)", c["cut"], n), i + 1
		}
	}
	if n := full["pairs_with_reset"].(int); n >= 8 {
		return reset + fmt.Sprintf("no cut reaches 10: run every stage with %d pairs (plan 3.4, G35)", n), 0
	}
	for i, c := range cuts[1:] {
		if n := c["pairs_with_reset"].(int); n >= 8 {
			return reset + fmt.Sprintf("fewer than 8 with every stage and no cut reaches 10: take cut %q with %d pairs (plan 3.4, G35)", c["cut"], n), i + 1
		}
	}
	return "fewer than 8 pairs with the reset and any cut: no main experiment (plan 3.4)", -1
}

// estimatedCuts are the cuts in the order of formal-plan.md 3.4, the order
// of the "cuts" of the output.
var estimatedCuts = []stage.Cut{stage.NoCut, stage.CutTypeScript, stage.CutTypeScriptAndJSDuck}

// cutEstimate sums, over the calibration trials, what a cut leaves of them.
type cutEstimate struct {
	// capped is the token cost under the caps and reached the stages
	// finished or stopped at; keptTime and allTime are the time cost of the
	// stages the cut keeps and of every stage, in seconds.
	capped, reached, keptTime, allTime float64
}

// estimate applies a cut to the calibration trials (G35): the costs of the
// stages it keeps are those measured with every stage, and the caps are
// those the trials of the cut's plan run under (cost.Caps.Plan).
func estimate(caps cost.Caps, trials []map[int]cost.Cost, cut stage.Cut) cutEstimate {
	caps.Plan = stage.PlanOf(cut)
	var e cutEstimate
	for _, all := range trials {
		t := cost.Cut(all, cut)
		e.capped += cost.CappedTrialCost(caps, t)
		e.reached += float64(stagesUnderCaps(caps, t))
		for k, c := range all {
			e.allTime += c.Time.Seconds()
			if _, ok := t[k]; ok {
				e.keptTime += c.Time.Seconds()
			}
		}
	}
	return e
}

// writeStagePlan writes the plan of the chosen cut (an index of
// estimatedCuts) to path; there is none to write without a main experiment.
func writeStagePlan(path string, chosen int) error {
	if chosen < 0 {
		return fmt.Errorf("no main experiment: no plan of stages to write")
	}
	return os.WriteFile(path, stage.PlanOf(estimatedCuts[chosen]).Format(), 0o644)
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
func calibrationTrials(runs string, fiveHour bool) ([]map[int]cost.Cost, float64, error) {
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
		recs, err := layout.Records(layout.Attempt(runs, a.Pair, a.Attempt))
		if err != nil {
			return nil, 0, err
		}
		for _, dir := range recs {
			perStage, h, err := calibrationTrial(dir, fiveHour)
			if err != nil {
				return nil, 0, blind.Error(dir, err) // blinding, G42
			}
			trials = append(trials, perStage)
			hours = math.Max(hours, h)
		}
	}
	return trials, hours, nil
}

// calibrationTrial returns the per-stage costs of one record and its
// wall-clock hours.
func calibrationTrial(dir string, fiveHour bool) (map[int]cost.Cost, float64, error) {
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
	p, err1 := os.Stat(filepath.Join(dir, "probe.json"))
	e, err2 := os.Stat(filepath.Join(dir, "summary.json"))
	if err1 != nil || err2 != nil {
		return nil, 0, fmt.Errorf("%s: no probe.json or summary.json", dir)
	}
	waits, err := usageWaits(filepath.Join(dir, "turns.jsonl"))
	if err != nil {
		return nil, 0, err
	}
	return s.Summary.PerStage, pairHours(e.ModTime().Sub(p.ModTime()), waits, fiveHour), nil
}

// stagesUnderCaps counts the stages a trial would finish or stop at under
// the caps, in stage order; a cut may leave gaps in the stage numbers.
func stagesUnderCaps(c cost.Caps, perStage map[int]cost.Cost) int {
	n := 0
	for _, k := range slices.Sorted(maps.Keys(perStage)) {
		n++
		if c.Reached(k, perStage[k]) {
			break
		}
	}
	return n
}

// sevenDayUse returns how much of the seven-day window the calibration pair
// used: the rise of unifiedWindows.seven_day.utilization over the rate-limit
// events of both trials within one window. It includes any other use of the
// account at the time, so it errs toward fewer pairs. The records of every
// attempt are read, in both layouts (harness/layout); a trial without a
// transcript is skipped.
func sevenDayUse(runs string) (float64, error) {
	attempts, _ := filepath.Glob(filepath.Join(runs, "pair*", "attempt*"))
	var recs []string
	for _, a := range attempts {
		rs, err := layout.Records(a)
		if err != nil {
			return 0, err
		}
		recs = append(recs, rs...)
	}
	lo, hi := map[int64]float64{}, map[int64]float64{}
	for _, rec := range recs {
		path := filepath.Join(rec, "transcript.jsonl")
		f, err := os.Open(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return 0, blind.Error(rec, err) // blinding, G42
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

// testabilityMeans returns the mean reported cost and the mean hours (the
// fixed agent and the measuring) of one testability measurement over the
// accepted pilot trials, pooled.
func testabilityMeans(runs string) (float64, float64, error) {
	f, err := os.Open(filepath.Join(runs, "done.txt"))
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	acc, err := dataset.ReadDone(f)
	if err != nil {
		return 0, 0, err
	}
	sum, secs, n := 0.0, 0.0, 0
	for _, a := range acc {
		recs, err := layout.Records(layout.Attempt(runs, a.Pair, a.Attempt))
		if err != nil {
			return 0, 0, err
		}
		for _, rec := range recs {
			tf, err := os.Open(filepath.Join(rec, "testability.jsonl"))
			if err != nil {
				continue
			}
			sc := bufio.NewScanner(tf)
			for sc.Scan() {
				var r struct {
					Cost    float64 `json:"reported_cost"`
					Agent   float64 `json:"agent_wall_s"`
					Measure float64 `json:"measure_wall_s"`
				}
				if json.Unmarshal(sc.Bytes(), &r) == nil {
					sum += r.Cost
					secs += r.Agent + r.Measure
					n++
				}
			}
			tf.Close()
		}
	}
	if n == 0 {
		return 0, 0, fmt.Errorf("no testability measurements in %s; run cmd/testability first", runs)
	}
	return sum / float64(n), secs / float64(n) / 3600, nil
}
