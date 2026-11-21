package stage_test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/internal/formalplan"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// planRequests parses appendix A.2 of the formal plan into stage -> type -> text.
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
	k := 0
	for _, line := range strings.Split(a2, "\n") {
		if m := regexp.MustCompile(`^#### 段階 (\d+)`).FindStringSubmatch(line); m != nil {
			k, _ = strconv.Atoi(m[1])
			got[k] = map[stage.RequestType]string{}
		} else if m := regexp.MustCompile(`^- ([abc])：(.*)$`).FindStringSubmatch(line); m != nil {
			got[k][types[m[1]]] = m[2]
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
