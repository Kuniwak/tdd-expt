package stage_test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/internal/formalplan"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// planRequests parses appendix A.2 of the formal plan into stage -> type ->
// text. A quoted line under a stage is the supplement that follows the text
// of every type at that stage.
func planRequests(t *testing.T) (string, map[int]map[stage.RequestType]string) {
	t.Helper()
	plan := formalplan.Read(t)
	m := regexp.MustCompile(`(?m)^> (TypeScript で、.*)$`).FindStringSubmatch(plan)
	if m == nil {
		t.Fatal("fixed sentence not found in the plan")
	}
	fixed := m[1]
	a2 := formalplan.Section(t, plan, "### A.2 依頼文の全文", "### A.3")
	types := map[string]stage.RequestType{"a": stage.TypeA, "b": stage.TypeB, "c": stage.TypeC}
	got := map[int]map[stage.RequestType]string{}
	supplements := map[int]string{}
	k := 0
	for _, line := range strings.Split(a2, "\n") {
		if m := regexp.MustCompile(`^#### 段階 (\d+)`).FindStringSubmatch(line); m != nil {
			k, _ = strconv.Atoi(m[1])
			got[k] = map[stage.RequestType]string{}
		} else if m := regexp.MustCompile(`^- ([abc])：(.*)$`).FindStringSubmatch(line); m != nil {
			got[k][types[m[1]]] = m[2]
		} else if m := regexp.MustCompile(`^> (.*)$`).FindStringSubmatch(line); m != nil && k > 0 {
			supplements[k] += m[1]
		}
	}
	for k, s := range supplements {
		for tau := range got[k] {
			got[k][tau] += s
		}
	}
	return fixed, got
}

func TestRequest_shouldMatchFormalPlan(t *testing.T) {
	// setup
	fixed, want := planRequests(t)
	if len(want) != stage.Count {
		t.Fatalf("plan has %d stages, want %d", len(want), stage.Count)
	}

	for k := 1; k <= stage.Count; k++ {
		for _, tau := range []stage.RequestType{stage.TypeA, stage.TypeB, stage.TypeC} {
			expected := want[k][tau]
			if k == stage.FirstJSDoc {
				expected = fixed + expected
			}

			// execute
			got := stage.Request(tau, k)

			// assert
			if got != expected {
				t.Errorf("stage %d type %d: want %q, got %q", k, tau, expected, got)
			}
		}
	}
}

func TestInstruction_shouldMatchFormalPlan(t *testing.T) {
	// setup
	a1 := formalplan.Section(t, formalplan.Read(t), "### A.1 CLAUDE.md", "### A.2")
	m := regexp.MustCompile("(?s)```markdown\n(.*?)\n```").FindStringSubmatch(a1)
	if m == nil {
		t.Fatal("CLAUDE.md block not found in appendix A.1")
	}

	// execute
	got := stage.Instruction()

	// assert
	if got != m[1]+"\n" {
		t.Errorf("CLAUDE.md differs from appendix A.1")
	}
}

func TestPlanRequest_shouldMatchAppendixA4AtTheModeStageAfterACut(t *testing.T) {
	// setup
	a4 := formalplan.Section(t, formalplan.Read(t), "### A.4 段階を削った場合のモードの段階の依頼文", "## 付録 C")
	types := map[string]stage.RequestType{"a": stage.TypeA, "b": stage.TypeB, "c": stage.TypeC}
	want := map[stage.RequestType]string{}
	supplement := ""
	for _, line := range strings.Split(a4, "\n") {
		if m := regexp.MustCompile(`^- ([abc])：(.*)$`).FindStringSubmatch(line); m != nil {
			want[types[m[1]]] = m[2]
		} else if m := regexp.MustCompile(`^> (.*)$`).FindStringSubmatch(line); m != nil {
			supplement += m[1]
		}
	}
	if len(want) != 3 || supplement == "" {
		t.Fatalf("appendix A.4 has %d types and supplement %q", len(want), supplement)
	}

	for _, c := range []stage.Cut{stage.CutTypeScript, stage.CutTypeScriptAndJSDuck} {
		for tau, text := range want {
			// execute
			got := stage.PlanOf(c).Request(tau, stage.Mode)

			// assert
			if got != text+supplement {
				t.Errorf("%v type %d: want %q, got %q", c, tau, text+supplement, got)
			}
		}
	}
}
