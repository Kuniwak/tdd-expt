package protocol_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/internal/formalplan"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
)

// planA3 returns the code blocks of appendix A.3 keyed by the bold label
// preceding each block, and the mode suffix template.
func planA3(t *testing.T) (map[string]string, string) {
	t.Helper()
	a3 := formalplan.Section(t, formalplan.Read(t), "### A.3", "## 付録 C")
	blocks := map[string]string{}
	label := ""
	parts := strings.Split(a3, "```")
	for i, part := range parts {
		if i%2 == 1 {
			blocks[label] = strings.TrimSpace(part)
			continue
		}
		if m := regexp.MustCompile(`\*\*([^*]+)\*\*`).FindAllStringSubmatch(part, -1); m != nil {
			label = m[len(m)-1][1]
		}
	}
	m := regexp.MustCompile("「(（モード: `<μ>`）)」").FindStringSubmatch(a3)
	if m == nil {
		t.Fatal("mode suffix not found in appendix A.3")
	}
	return blocks, m[1]
}

func TestMessages_shouldMatchFormalPlan(t *testing.T) {
	// setup
	blocks, modeSuffix := planA3(t)
	fill := func(label, input, mode string) string {
		block, ok := blocks[label]
		if !ok {
			t.Fatalf("block %q not found in appendix A.3", label)
		}
		suffix := ""
		if mode != "" {
			suffix = strings.Replace(modeSuffix, "<μ>", mode, 1)
		}
		return strings.NewReplacer("<入力>", input, "<モード>", suffix).Replace(block)
	}
	testCases := map[string]struct {
		counterexample protocol.Counterexample
		want           string
	}{
		"accept rejected": {
			counterexample: protocol.Counterexample{Outcome: protocol.AcceptRejected, Input: "a|b"},
			want:           fill("要求が accept で、拒否した場合", "a|b", ""),
		},
		"reject accepted": {
			counterexample: protocol.Counterexample{Outcome: protocol.RejectAccepted, Input: "a||b"},
			want:           fill("要求が reject で、受理した場合", "a||b", ""),
		},
		"reject accepted in a mode": {
			counterexample: protocol.Counterexample{Outcome: protocol.RejectAccepted, Input: "a<b>", Mode: requirement.ModeClosure},
			want:           fill("要求が reject で、受理した場合", "a<b>", "closure"),
		},
		"timeout": {
			counterexample: protocol.Counterexample{Outcome: protocol.Timeout, Input: "(((a"},
			want:           fill("時間切れの場合", "(((a", ""),
		},
		"uncallable": {
			counterexample: protocol.Counterexample{Outcome: protocol.Uncallable, Error: "<読み込みまたは呼び出しのエラーメッセージの先頭 1 行>"},
			want:           fill("呼び出せない場合", "", ""),
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := tc.counterexample.Message()

			// assert
			if got != tc.want {
				t.Errorf("want %q, got %q", tc.want, got)
			}
		})
	}
}

func TestFixedMessages_shouldMatchFormalPlan(t *testing.T) {
	// setup
	blocks, _ := planA3(t)
	testCases := map[string]struct {
		got   string
		label string
	}{
		"interrupt": {got: protocol.Interrupt, label: "ツールの実行が 60 秒を超えた場合の介入"},
		"resume":    {got: protocol.Resume, label: "利用上限で止まったターンの再開"},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			want := blocks[tc.label]

			// assert
			if tc.got != want {
				t.Errorf("want %q, got %q", want, tc.got)
			}
		})
	}
}
