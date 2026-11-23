package stage

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Cut is a way of cutting stages of formal-plan.md 3.4: whole schools are
// removed from the end, the mode stage 42 stays last but for the deletion,
// and the deletion stage 43 goes with JSDuck.
type Cut int

const (
	NoCut Cut = iota
	// CutTypeScript removes TypeScript's stages 33..41.
	CutTypeScript
	// CutTypeScriptAndJSDuck also removes JSDuck's stages 29..32 and the
	// deletion stage 43.
	CutTypeScriptAndJSDuck
)

// cuts lists the cuts in the order formal-plan.md 3.4 tries them.
var cuts = [...]Cut{NoCut, CutTypeScript, CutTypeScriptAndJSDuck}

func (c Cut) String() string {
	return [...]string{"none", "typescript", "typescript+jsduck"}[c]
}

// Plan is the sequence of stages a trial runs (formal-plan.md 3.4). Stages
// keep their numbers of formal-plan.md 1.2 in every plan; Position gives the
// order they run in, the k of the analysis after a cut (G75).
//
// The zero value is Full, every stage 1..Count.
type Plan struct{ cut Cut }

// Full runs every stage.
var Full = Plan{}

// PlanOf returns the plan the cut leaves.
func PlanOf(c Cut) Plan {
	return Plan{cut: c}
}

// Cut returns the cut that leaves the plan.
func (p Plan) Cut() Cut {
	return p.cut
}

// LastSyntax returns the last stage of the plan that adds a syntax element.
func (p Plan) LastSyntax() int {
	switch p.cut {
	case CutTypeScript:
		return FirstTypeScript - 1
	case CutTypeScriptAndJSDuck:
		return FirstJSDuck - 1
	}
	return LastSyntax
}

// Stages returns the stages of the plan in the order they run: the syntax
// stages up to LastSyntax, the mode stage, and the deletion stage if the
// deleted "/" union was introduced.
func (p Plan) Stages() []int {
	out := make([]int, 0, Count)
	for k := FirstJSDoc; k <= p.LastSyntax(); k++ {
		out = append(out, k)
	}
	out = append(out, Mode)
	if p.LastSyntax() >= DeletedSyntax {
		out = append(out, Deletion)
	}
	return out
}

// Contains reports whether the plan runs stage k.
func (p Plan) Contains(k int) bool {
	return k >= FirstJSDoc && k <= p.LastSyntax() || k == Mode || k == Deletion && p.LastSyntax() >= DeletedSyntax
}

// Last returns the last stage of the plan.
func (p Plan) Last() int {
	s := p.Stages()
	return s[len(s)-1]
}

// Next returns the stage that follows stage k. It panics if k is not a stage
// of the plan or is its last stage.
func (p Plan) Next(k int) int {
	if !p.Contains(k) || k == p.Last() {
		panic("stage: Next called with a stage that has no next stage in the plan")
	}
	return p.Stages()[p.Position(k)]
}

// Position returns the place of stage k in the order the plan runs its
// stages, counted from 1. It panics if the plan does not run stage k.
func (p Plan) Position(k int) int {
	i := slices.Index(p.Stages(), k)
	if i < 0 {
		panic("stage: Position called with a stage outside the plan")
	}
	return i + 1
}

// Syntax returns the syntax stage whose elements and oracles hold at stage k
// of the plan (E_{<=k} and O_k of formal-plan.md 1.3, 1.4): k itself at a
// syntax stage, and the plan's last syntax stage at the mode and deletion
// stages, which add no syntax. It panics if the plan does not run stage k.
func (p Plan) Syntax(k int) int {
	if !p.Contains(k) {
		panic("stage: Syntax called with a stage outside the plan")
	}
	return min(k, p.LastSyntax())
}

// Dialects returns the dialects whose stages the plan runs, in order.
func (p Plan) Dialects() []Dialect {
	var out []Dialect
	for _, d := range Dialects {
		if d.First() <= p.LastSyntax() {
			out = append(out, d)
		}
	}
	return out
}

// Request returns q_{tau,k} of the plan (appendix A.2): that of the full
// plan, but at the mode stage after a cut, whose request names only the
// modes of the dialects left (appendix A.4). It panics if the plan does not
// run stage k.
func (p Plan) Request(tau RequestType, k int) string {
	if !p.Contains(k) {
		panic("stage: Request called with a stage outside the plan")
	}
	if k == Mode && p.cut != NoCut {
		return requests.CutMode.text(tau)
	}
	return Request(tau, k)
}

// PlanFile is the name of the file that holds the plan of a trial record and
// of a runs directory of the main experiment.
const PlanFile = "stage-plan.txt"

// Format returns the text of the plan's file: a comment naming the cut and
// the stages in the order they run, separated by spaces.
func (p Plan) Format() []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "# cut: %s (formal-plan.md 3.4)\n", p.cut)
	for i, k := range p.Stages() {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(strconv.Itoa(k))
	}
	b.WriteByte('\n')
	return []byte(b.String())
}

// ParsePlan reads a plan's file: the stages in the order they run, separated
// by white space, with comments from "#" to the end of a line. The stages
// must be those of a cut of formal-plan.md 3.4.
func ParsePlan(b []byte) (Plan, error) {
	var stages []int
	for _, line := range strings.Split(string(b), "\n") {
		line, _, _ = strings.Cut(line, "#")
		for _, f := range strings.Fields(line) {
			k, err := strconv.Atoi(f)
			if err != nil {
				return Plan{}, fmt.Errorf("stage plan: %q is not a stage", f)
			}
			stages = append(stages, k)
		}
	}
	for _, c := range cuts {
		if slices.Equal(stages, PlanOf(c).Stages()) {
			return PlanOf(c), nil
		}
	}
	return Plan{}, fmt.Errorf("stage plan: %v is not a cut of formal-plan.md 3.4", stages)
}

// LoadPlan reads the plan of a file; an empty path is the full plan.
func LoadPlan(path string) (Plan, error) {
	if path == "" {
		return Full, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return Plan{}, err
	}
	p, err := ParsePlan(b)
	if err != nil {
		return Plan{}, fmt.Errorf("%s: %w", path, err)
	}
	return p, nil
}

// RecordPlan reads the plan a trial record ran (its PlanFile). A record
// without one ran every stage: it was made before the plans were recorded.
func RecordPlan(rec string) (Plan, error) {
	path := filepath.Join(rec, PlanFile)
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return Full, nil
	}
	return LoadPlan(path)
}
