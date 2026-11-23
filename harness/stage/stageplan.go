package stage

// Plan is the sequence of stages a trial runs (formal-plan.md 3.4). Stages
// keep their numbers of formal-plan.md 1.2 in every plan; Position gives the
// order they run in, the k of the analysis after a cut (G75).
//
// The zero value is Full, every stage 1..Count.
type Plan struct{}

// Full runs every stage.
var Full = Plan{}

// LastSyntax returns the last stage of the plan that adds a syntax element.
func (p Plan) LastSyntax() int {
	return LastSyntax
}

// Stages returns the stages of the plan in the order they run.
func (p Plan) Stages() []int {
	out := make([]int, 0, Count)
	for k := FirstJSDoc; k <= Count; k++ {
		out = append(out, k)
	}
	return out
}

// Contains reports whether the plan runs stage k.
func (p Plan) Contains(k int) bool {
	return k >= FirstJSDoc && k <= Count
}

// Last returns the last stage of the plan.
func (p Plan) Last() int {
	return Count
}

// Next returns the stage that follows stage k. It panics if k is not a stage
// of the plan or is its last stage.
func (p Plan) Next(k int) int {
	if !p.Contains(k) || k == p.Last() {
		panic("stage: Next called with a stage that has no next stage in the plan")
	}
	return k + 1
}

// Position returns the place of stage k in the order the plan runs its
// stages, counted from 1. It panics if the plan does not run stage k.
func (p Plan) Position(k int) int {
	if !p.Contains(k) {
		panic("stage: Position called with a stage outside the plan")
	}
	return k
}

// Syntax returns the syntax stage whose elements and oracles hold at stage k
// of the plan (E_{<=k} and O_k of formal-plan.md 1.3, 1.4): k itself at a
// syntax stage, and the plan's last syntax stage at the mode and deletion
// stages, which add no syntax.
func (p Plan) Syntax(k int) int {
	return min(k, p.LastSyntax())
}

// Request returns q_{tau,k} of the plan (appendix A.2).
func (p Plan) Request(tau RequestType, k int) string {
	return Request(tau, k)
}
