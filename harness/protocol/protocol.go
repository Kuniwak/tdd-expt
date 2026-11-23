// Package protocol decides the harness's next message at the end of a turn
// (formal-plan.md 1.9, appendix A.3).
package protocol

import (
	"slices"
	"strconv"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// Outcome is how the implementation went wrong on a counterexample.
type Outcome int

const (
	// AcceptRejected means the requirement was accept but parse threw.
	AcceptRejected Outcome = iota
	// RejectAccepted means the requirement was reject but parse returned.
	RejectAccepted
	// Timeout means a call took longer than theta = 60 seconds.
	Timeout
	// Uncallable means src/index.ts failed to load or parse is not a function.
	Uncallable
)

// Counterexample is the input x* reported when scoring fails (formal-plan.md 1.6).
type Counterexample struct {
	Outcome Outcome
	Input   string
	// Mode is the mode of the call, or requirement.ModeNone for modeless calls.
	Mode requirement.Mode
	// Error is the load or call error message, used only when Outcome is Uncallable.
	Error string
}

// Result is the outcome of scoring the implementation at the end of a turn.
type Result struct {
	// Counterexample is nil when the implementation passed.
	Counterexample *Counterexample
	// More holds the further counterexamples sent with Counterexample, at a
	// stage that sends several (CounterexampleLimit); it is empty otherwise,
	// so a result with one counterexample is recorded as before.
	More []Counterexample `json:",omitempty"`
}

// Counterexamples returns every counterexample of the result in order.
func (r Result) Counterexamples() []Counterexample {
	if r.Counterexample == nil {
		return nil
	}
	return append([]Counterexample{*r.Counterexample}, r.More...)
}

// Several returns the result that sends the counterexamples in order, or a
// pass when there are none.
func Several(ces []Counterexample) Result {
	if len(ces) == 0 {
		return Result{}
	}
	first := ces[0]
	r := Result{Counterexample: &first}
	if len(ces) > 1 {
		r.More = slices.Clone(ces[1:])
	}
	return r
}

// Message returns the send-back message of appendix A.3 for the result's
// counterexample, or "" when the implementation passed. Several
// counterexamples are listed in one message, each with the sentence and the
// input line of its own outcome.
func (r Result) Message() string {
	ces := r.Counterexamples()
	switch len(ces) {
	case 0:
		return ""
	case 1:
		return ces[0].Message()
	}
	lines := []string{"お任せします。いまは次の " + strconv.Itoa(len(ces)) + " 件の入力の結果が期待と違います。"}
	for i, c := range ces {
		lines = append(lines, strconv.Itoa(i+1)+". "+complaint(c.Outcome), "   "+inputLine(c))
	}
	return strings.Join(lines, "\n")
}

// Step is what the harness does next.
type Step struct {
	Message string
	Stage   int
	// Done is true when the trial is complete; Message is then empty.
	Done bool
}

// Next returns the next step after a turn that ended at stage k.
func Next(tau stage.RequestType, k int, r Result) Step {
	return NextIn(stage.Full, tau, k, r)
}

// NextIn returns the next step after a turn that ended at stage k of the
// plan: the plan's next stage with its request, or done after its last.
func NextIn(p stage.Plan, tau stage.RequestType, k int, r Result) Step {
	if r.Counterexample != nil {
		return Step{Message: r.Message(), Stage: k}
	}
	if k == p.Last() {
		return Step{Stage: k, Done: true}
	}
	next := p.Next(k)
	return Step{Message: p.Request(tau, next), Stage: next}
}

// Message returns the send-back message of appendix A.3 for the counterexample.
func (c Counterexample) Message() string {
	if c.Outcome == Uncallable {
		return "お任せします。いまは `src/index.ts` の `parse(input)` が呼べません。\nエラー: " + firstLine(c.Error)
	}
	return "お任せします。" + complaint(c.Outcome) + "\n" + inputLine(c)
}

func complaint(o Outcome) string {
	switch o {
	case AcceptRejected:
		return "いまはこの入力がエラーになりますが、受理してほしいです。"
	case RejectAccepted:
		return "いまはこの入力が受理されますが、エラーにしてほしいです。"
	case Timeout:
		return "いまはこの入力の処理が終わりません。"
	default:
		panic("protocol: unknown outcome")
	}
}

func inputLine(c Counterexample) string {
	line := "入力: `" + c.Input + "`"
	if c.Mode != requirement.ModeNone {
		line += "（モード: `" + c.Mode.Argument() + "`）"
	}
	return line
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

// Scope is the range a sample is drawn from (formal-plan.md 1.5).
type Scope int

const (
	PerTurn Scope = iota
	Milestone
)

// ScopeOf returns the scope scored at the end of a turn at stage k (formal-plan.md 1.9, rule 1).
func ScopeOf(k int) Scope {
	if stage.IsMilestone(k) {
		return Milestone
	}
	return PerTurn
}

// Messages sent outside the end-of-turn rule (appendix A.3).
const (
	// Interrupt is sent after a tool call runs longer than 60 seconds.
	Interrupt = "今何を待っていますか？"
	// Resume is sent to a turn stopped by the usage limit once it is lifted.
	Resume = "続けてください。"
)

// ModeCounterexamples is how many counterexamples are sent at once at the
// stage of the modes (the user's decision of 2026-11-23): there, the
// differences between three real parsers take one send-back each when sent
// one at a time, which a user would not keep doing.
const ModeCounterexamples = 20

// CounterexampleLimit returns how many counterexamples a scoring at stage k
// sends at most: ModeCounterexamples at stage.Mode, 1 elsewhere
// (formal-plan.md 1.6).
func CounterexampleLimit(k int) int {
	if k == stage.Mode {
		return ModeCounterexamples
	}
	return 1
}
