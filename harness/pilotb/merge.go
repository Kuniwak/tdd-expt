package pilotb

import (
	"fmt"

	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// The stronger subject of docs/pilot-b-plan.md 8.4 (DR-114 Q3): two
// neighbouring stages make one (11 and 12, 13 and 14, ...). A merged stage
// is named by its first stage k and adds the elements of k and k+1: its
// request joins the type-a requests of the two stages, and a turn passes
// when the scoring of stage k and then that of stage k+1 both pass.

// FirstCountedMerged is the first stage of the main quantity with merged
// stages: the pair of 11 and 12 takes over the project and is left out, so
// the quantity sums the pairs from 13 and 14 to 19 and 20.
const FirstCountedMerged = 13

// CheckMerge tells whether the stages first..last split into the pairs of
// 8.4, which start at stage 11.
func CheckMerge(first, last int) error {
	if first < takeover || (first-takeover)%2 != 0 || last > stage.LastSyntax || last <= first || (last-first+1)%2 != 0 {
		return fmt.Errorf("pilotb: stages %d..%d do not split into pairs of syntax stages from %d", first, last, takeover)
	}
	return nil
}

// MergedRequest is the request of the merged stage k: the requests of
// stages k and k+1, one after the other.
func MergedRequest(tau stage.RequestType, k int) string {
	return stage.Request(tau, k) + stage.Request(tau, k+1)
}

// MergedOpening is the first message of a trial with merged stages from k,
// in a new session on the existing project (stage.Continuation).
func MergedOpening(tau stage.RequestType, k int) string {
	return stage.ProjectNote + MergedRequest(tau, k)
}

// MergedNext is the step after a turn at the merged stage k of a trial whose
// last stage is last: the counterexample again at k, the next pair, or done
// after the pair that ends at last.
func MergedNext(tau stage.RequestType, last, k int, r protocol.Result) protocol.Step {
	switch {
	case r.Counterexample != nil:
		return protocol.Step{Message: r.Message(), Stage: k}
	case k+1 >= last:
		return protocol.Step{Stage: k, Done: true}
	}
	return protocol.Step{Message: MergedRequest(tau, k+2), Stage: k + 2}
}

// ScoreStage scores the implementation at a stage with its scope; n counts
// the scorings at that stage so far.
type ScoreStage func(k int, scope protocol.Scope, n int) (protocol.Result, error)

// MergedScorer scores the turns of merged stages: stage k, then, if it
// passed, stage k+1. Each stage counts its own scorings, which pick its
// samples (formal-plan.md 1.5).
type MergedScorer struct {
	score ScoreStage
	scope func(k int) protocol.Scope
	n     map[int]int
}

// NewMergedScorer returns a scorer of merged stages over the scoring of
// single stages and their scopes.
func NewMergedScorer(score ScoreStage, scope func(k int) protocol.Scope) *MergedScorer {
	return &MergedScorer{score: score, scope: scope, n: map[int]int{}}
}

// Score scores a turn at the merged stage k: the result of stage k when it
// has a counterexample, that of stage k+1 otherwise.
func (m *MergedScorer) Score(k int) (protocol.Result, error) {
	for _, j := range []int{k, k + 1} {
		r, err := m.score(j, m.scope(j), m.n[j])
		m.n[j]++
		if err != nil || r.Counterexample != nil || j == k+1 {
			return r, err
		}
	}
	panic("unreachable")
}
