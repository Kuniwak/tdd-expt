package protocol_test

import (
	"os"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
)

// planA3 returns the code blocks of appendix A.3 of the formal plan.
func planA3(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile("../../docs/formal-plan.md")
	if err != nil {
		t.Fatal(err)
	}
	plan := string(data)
	a3 := plan[strings.Index(plan, "### A.3"):strings.Index(plan, "## 付録 C")]
	parts := strings.Split(a3, "```")
	var blocks []string
	for i := 1; i < len(parts); i += 2 {
		blocks = append(blocks, strings.TrimSpace(parts[i]))
	}
	return blocks
}

func TestMessages_shouldMatchFormalPlan(t *testing.T) {
	// setup
	blocks := planA3(t)
	placeholder := protocol.Counterexample{Input: "<入力>", Mode: requirement.ModeNone}
	testCases := map[string]struct {
		got  string
		want string
	}{
		"accept rejected": {
			got:  sendBack(protocol.AcceptRejected, placeholder),
			want: strings.Replace(blocks[0], "<モード>", "", 1),
		},
		"reject accepted": {
			got:  sendBack(protocol.RejectAccepted, placeholder),
			want: strings.Replace(blocks[1], "<モード>", "", 1),
		},
		"timeout": {
			got:  sendBack(protocol.Timeout, placeholder),
			want: strings.Replace(blocks[2], "<モード>", "", 1),
		},
		"uncallable": {
			got:  sendBack(protocol.Uncallable, protocol.Counterexample{Error: "<読み込みまたは呼び出しのエラーメッセージの先頭 1 行>"}),
			want: blocks[3],
		},
		"interrupt": {got: protocol.Interrupt, want: blocks[4]},
		"resume":    {got: protocol.Resume, want: blocks[5]},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// assert
			if tc.got != tc.want {
				t.Errorf("want %q, got %q", tc.want, tc.got)
			}
		})
	}
}

func sendBack(o protocol.Outcome, c protocol.Counterexample) string {
	c.Outcome = o
	return protocol.Next(0, 3, protocol.Result{Counterexample: c}).Message
}
