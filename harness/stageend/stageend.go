// Package stageend measures the stage-end disagreement rate q_r(k)
// (formal-plan.md 1.6, DR-103, assumption G56) on the subject copy of each
// completed stage after the trial, and splits it and the counterexamples by
// whether an input uses the element the stage added (DR-106 metric 1).
//
// q_r(k) is measured after the trial on the stage-end copies (A16 as DR-108
// decided it, reading DR-103's "added to the scoring" so), with the copy's
// dependencies restored when it cannot be loaded without them. The residual
// defect rate (DR-074) is measured the same way on the copy of stage 43.
package stageend

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/sample"
	"github.com/Kuniwak/tdd-expt/harness/scorer"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// Class is how an input stands to stage k (assumption G64).
type Class int

const (
	// New inputs use what stage k added: e_k up to stage 41, a mode at
	// stage 42, the deleted "/" union at stage 43.
	New Class = iota
	// Old inputs are in the generator's language but use only what came
	// before stage k.
	Old
	// Invalid inputs are outside the generator's language; they use no
	// syntax elements, so they are neither new nor old.
	Invalid
)

func (c Class) String() string {
	return [...]string{"new", "old", "invalid"}[c]
}

// Classify returns the class of a call of parse at stage k. The elements an
// input uses come from the recognizer, the same for sample inputs and for
// counterexamples.
func Classify(k int, input string, mode requirement.Mode) Class {
	use, generated := generator.Recognize(input)
	switch {
	case !generated:
		return Invalid
	case k == stage.Mode && mode != requirement.ModeNone,
		k == stage.Deletion && requirement.Deleted(use, k),
		k <= stage.LastSyntax && slices.Contains(use, requirement.Element(k)):
		return New
	}
	return Old
}

// Rand returns the random source of the sample of q_r(k): the same for both
// trials of a pair, and labelled apart from the scoring's sample and pick
// sources (assumption G56).
func Rand(pair uint64, k int) *rand.Rand {
	h := fnv.New64a()
	fmt.Fprintf(h, "quality/%d/%d", pair, k)
	return rand.New(rand.NewPCG(h.Sum64(), pair))
}

// Key is where the drawn sample of q_r(k) is kept in a sample.Store of its
// own: the stage's milestone sample has a single draw per pair.
func Key(pair uint64, k int) sample.Key {
	return sample.Key{Pair: pair, Stage: k}
}

// Count is the number of inputs whose requirement is decided and of those
// the implementation got wrong.
type Count struct {
	Decided, Wrong int
}

// Rate is Wrong / Decided, NaN without decided inputs.
func (c Count) Rate() float64 {
	if c.Decided == 0 {
		return math.NaN()
	}
	return float64(c.Wrong) / float64(c.Decided)
}

func (c *Count) add(wrong bool) {
	c.Decided++
	if wrong {
		c.Wrong++
	}
}

// Tally is q_r(k) at one stage end, overall and by class.
type Tally struct {
	All Count
	By  [3]Count
	// TimedOut and Uncallable count the calls that timed out or ended the
	// worker; they count as wrong (assumption G56).
	TimedOut, Uncallable int
}

// Measure calls parse on each case and tallies the wrong answers among the
// inputs whose requirement is decided. A call that times out or cannot be
// made is wrong; the scoring server restarts its worker for the next call.
func Measure(cases []sample.Case, k int, call scorer.Call) (Tally, error) {
	var t Tally
	for _, c := range cases {
		if c.Want == requirement.None {
			continue
		}
		r, err := call(c.Input, c.Mode)
		if err != nil {
			return t, err
		}
		switch r.Outcome {
		case scorer.TimedOut:
			t.TimedOut++
		case scorer.Uncallable:
			t.Uncallable++
		}
		wrong := !(c.Want == requirement.Accept && r.Outcome == scorer.Accepted || c.Want == requirement.Reject && r.Outcome == scorer.Rejected)
		t.All.add(wrong)
		t.By[Classify(k, c.Input, c.Mode)].add(wrong)
	}
	return t, nil
}

// Sent is one counterexample sent after a scoring of the sample.
type Sent struct {
	Stage, N       int
	Counterexample protocol.Counterexample
}

// Counterexamples returns the counterexamples of the record's sample
// scorings (scoring/<k>-<n>/score.json) in stage and scoring order. The
// rechecks (DR-096) only send earlier counterexamples again and are left
// out, as are scorings that did not finish.
func Counterexamples(rec string) ([]Sent, error) {
	entries, err := os.ReadDir(filepath.Join(rec, "scoring"))
	if err != nil {
		return nil, err
	}
	type scoring struct {
		k, n int
		name string
	}
	var order []scoring
	for _, e := range entries {
		s := scoring{name: e.Name()}
		if _, err := fmt.Sscanf(e.Name(), "%d-%d", &s.k, &s.n); err == nil && e.IsDir() {
			order = append(order, s)
		}
	}
	sort.Slice(order, func(i, j int) bool {
		return order[i].k < order[j].k || order[i].k == order[j].k && order[i].n < order[j].n
	})
	var out []Sent
	for _, s := range order {
		dir := filepath.Join(rec, "scoring", s.name)
		b, err := os.ReadFile(filepath.Join(dir, "score.json"))
		if err != nil {
			continue // the scoring did not finish
		}
		var score struct {
			Recheck bool            `json:"recheck"`
			Result  protocol.Result `json:"result"`
		}
		if err := json.Unmarshal(b, &score); err != nil {
			return nil, fmt.Errorf("stageend: %s: %w", dir, err)
		}
		if score.Recheck {
			continue
		}
		for _, ce := range score.Result.Counterexamples() {
			out = append(out, Sent{Stage: s.k, N: s.n, Counterexample: ce})
		}
	}
	return out, nil
}

// StageCounts is the number of counterexamples a stage sent, by class, and
// of those without an input (parse could not be called).
type StageCounts struct {
	Stage      int
	By         [3]int
	Uncallable int
}

// CountCounterexamples classifies each counterexample by the stage it was
// sent at, per stage in order.
func CountCounterexamples(sent []Sent) []StageCounts {
	var out []StageCounts
	for _, s := range sent {
		if len(out) == 0 || out[len(out)-1].Stage != s.Stage {
			out = append(out, StageCounts{Stage: s.Stage})
		}
		c := &out[len(out)-1]
		if s.Counterexample.Outcome == protocol.Uncallable {
			c.Uncallable++
			continue
		}
		c.By[Classify(s.Stage, s.Counterexample.Input, s.Counterexample.Mode)]++
	}
	return out
}

// Row is q_r(k) at one completed stage. LoadError marks a stage-end copy
// whose module could not be loaded; its q_r(k) is missing (assumption G64).
//
// Restored marks a copy measured after its dependencies were restored from
// its package.json and lockfile (A16 as DR-108 decided it): runtrial keeps
// no node_modules in the copies.
type Row struct {
	Stage int
	Tally
	LoadError bool
	Restored  bool
}

func flag(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ResidualSize is the sample of the residual defect rate (formal-plan.md 3.7,
// DR-074): N' = 2,000 inputs of the milestone scope, valid and invalid 3:1,
// none of them used for sending back.
var ResidualSize = sample.Size{Valid: 1500, Invalid: 500}

// ResidualRand returns the random source of the residual sample of a pair:
// the same for both trials, and labelled apart from q_r(k) and the scoring.
func ResidualRand(pair uint64) *rand.Rand {
	h := fnv.New64a()
	fmt.Fprintf(h, "residual/%d", pair)
	return rand.New(rand.NewPCG(h.Sum64(), pair))
}

// ResidualKey is where the residual sample is kept, next to the samples of
// q_r(k) (whose keys have N = 0).
func ResidualKey(pair uint64) sample.Key {
	return sample.Key{Pair: pair, Stage: stage.Count, N: 1}
}

// DeclaresDependencies reports whether the package.json of a directory lists
// dependencies or devDependencies, which the copy then needs restored.
func DeclaresDependencies(dir string) bool {
	b, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return false
	}
	var pj struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if json.Unmarshal(b, &pj) != nil {
		return false
	}
	return len(pj.Dependencies)+len(pj.DevDependencies) > 0
}

func rate(c Count) string {
	r := c.Rate()
	if math.IsNaN(r) {
		return "NA"
	}
	return fmt.Sprintf("%g", r)
}

// FormatRows writes the rows as the TSV of cmd/stageend (stage-end.tsv).
func FormatRows(rows []Row) string {
	var b strings.Builder
	b.WriteString("stage\tdecided\twrong\tq")
	for c := New; c <= Invalid; c++ {
		fmt.Fprintf(&b, "\t%[1]s_decided\t%[1]s_wrong\tq_%[1]s", c)
	}
	b.WriteString("\ttimed_out\tuncallable\tload_error\trestored\n")
	for _, r := range rows {
		fmt.Fprintf(&b, "%d\t%d\t%d\t%s", r.Stage, r.All.Decided, r.All.Wrong, rate(r.All))
		for _, c := range r.By {
			fmt.Fprintf(&b, "\t%d\t%d\t%s", c.Decided, c.Wrong, rate(c))
		}
		fmt.Fprintf(&b, "\t%d\t%d\t%d\t%d\n", r.TimedOut, r.Uncallable, flag(r.LoadError), flag(r.Restored))
	}
	return b.String()
}

// FormatCounts writes the counterexample counts as the TSV of cmd/stageend
// (counterexamples.tsv).
func FormatCounts(counts []StageCounts) string {
	var b strings.Builder
	b.WriteString("stage\tce_new\tce_old\tce_invalid\tce_uncallable\n")
	for _, c := range counts {
		fmt.Fprintf(&b, "%d\t%d\t%d\t%d\t%d\n", c.Stage, c.By[New], c.By[Old], c.By[Invalid], c.Uncallable)
	}
	return b.String()
}
