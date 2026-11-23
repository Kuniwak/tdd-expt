package stage_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/stage"
)

func seq(first, last int) []int {
	var out []int
	for k := first; k <= last; k++ {
		out = append(out, k)
	}
	return out
}

func TestPlanStages_shouldFollowFormalPlan34(t *testing.T) {
	testCases := map[string]struct {
		plan stage.Plan
		want []int
	}{
		"no cut":             {stage.Full, seq(1, 43)},
		"TypeScript cut":     {stage.PlanOf(stage.CutTypeScript), append(seq(1, 32), 42, 43)},
		"and JSDuck cut too": {stage.PlanOf(stage.CutTypeScriptAndJSDuck), append(seq(1, 28), 42)},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := tc.plan.Stages()

			// assert
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}

func TestPlan_shouldAgreeWithItsStages(t *testing.T) {
	for _, c := range []stage.Cut{stage.NoCut, stage.CutTypeScript, stage.CutTypeScriptAndJSDuck} {
		p := stage.PlanOf(c)
		t.Run(c.String(), func(t *testing.T) {
			// setup
			stages := p.Stages()

			// assert
			if p.Last() != stages[len(stages)-1] {
				t.Errorf("Last = %d, want %d", p.Last(), stages[len(stages)-1])
			}
			for i, k := range stages {
				if !p.Contains(k) {
					t.Errorf("Contains(%d) = false", k)
				}
				if p.Position(k) != i+1 {
					t.Errorf("Position(%d) = %d, want %d", k, p.Position(k), i+1)
				}
				if i+1 < len(stages) && p.Next(k) != stages[i+1] {
					t.Errorf("Next(%d) = %d, want %d", k, p.Next(k), stages[i+1])
				}
			}
			for k := 0; k <= stage.Count+1; k++ {
				in := false
				for _, s := range stages {
					in = in || s == k
				}
				if p.Contains(k) != in {
					t.Errorf("Contains(%d) = %v, want %v", k, p.Contains(k), in)
				}
			}
		})
	}
}

func TestPlanSyntax_shouldBeTheLastSyntaxStageAtTheModeAndDeletion(t *testing.T) {
	testCases := map[string]struct {
		plan       stage.Plan
		lastSyntax int
	}{
		"no cut":             {stage.Full, 41},
		"TypeScript cut":     {stage.PlanOf(stage.CutTypeScript), 32},
		"and JSDuck cut too": {stage.PlanOf(stage.CutTypeScriptAndJSDuck), 28},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// assert
			if tc.plan.LastSyntax() != tc.lastSyntax {
				t.Errorf("LastSyntax = %d, want %d", tc.plan.LastSyntax(), tc.lastSyntax)
			}
			for _, k := range tc.plan.Stages() {
				want := k
				if k > tc.lastSyntax {
					want = tc.lastSyntax
				}
				if got := tc.plan.Syntax(k); got != want {
					t.Errorf("Syntax(%d) = %d, want %d", k, got, want)
				}
			}
		})
	}
}

func TestPlanDialects_shouldListTheDialectsWithStagesInThePlan(t *testing.T) {
	testCases := map[string]struct {
		plan stage.Plan
		want []stage.Dialect
	}{
		"no cut":             {stage.Full, []stage.Dialect{stage.JSDoc, stage.Closure, stage.JSDuck, stage.TypeScript}},
		"TypeScript cut":     {stage.PlanOf(stage.CutTypeScript), []stage.Dialect{stage.JSDoc, stage.Closure, stage.JSDuck}},
		"and JSDuck cut too": {stage.PlanOf(stage.CutTypeScriptAndJSDuck), []stage.Dialect{stage.JSDoc, stage.Closure}},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := tc.plan.Dialects()

			// assert
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}

func TestPlanMilestones_shouldMatchTheTableOfFormalPlan34(t *testing.T) {
	// The positions of the milestones after a cut (formal-plan.md 3.4,
	// analysis/stages.R cut_milestones).
	testCases := map[string]struct {
		plan stage.Plan
		want []int
	}{
		"no cut":             {stage.Full, []int{19, 28, 32, 41, 42, 43}},
		"TypeScript cut":     {stage.PlanOf(stage.CutTypeScript), []int{19, 28, 32, 33, 34}},
		"and JSDuck cut too": {stage.PlanOf(stage.CutTypeScriptAndJSDuck), []int{19, 28, 29}},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			var got []int
			for _, k := range tc.plan.Stages() {
				if stage.IsMilestone(k) {
					got = append(got, tc.plan.Position(k))
				}
			}

			// assert
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}

func TestPlan_shouldPanicOutsideItsStages(t *testing.T) {
	p := stage.PlanOf(stage.CutTypeScript)
	testCases := map[string]func(){
		"Position of a cut stage": func() { p.Position(33) },
		"Next of a cut stage":     func() { p.Next(35) },
		"Next of the last stage":  func() { p.Next(43) },
		"Syntax of a cut stage":   func() { p.Syntax(41) },
		"Position of stage 0":     func() { stage.Full.Position(0) },
		"Position after 43":       func() { stage.Full.Position(44) },
	}

	for name, f := range testCases {
		t.Run(name, func(t *testing.T) {
			// assert
			defer func() {
				if recover() == nil {
					t.Error("want a panic")
				}
			}()

			// execute
			f()
		})
	}
}

func TestParsePlan_shouldReadWhatFormatWrites(t *testing.T) {
	for _, c := range []stage.Cut{stage.NoCut, stage.CutTypeScript, stage.CutTypeScriptAndJSDuck} {
		t.Run(c.String(), func(t *testing.T) {
			// setup
			p := stage.PlanOf(c)

			// execute
			got, err := stage.ParsePlan(p.Format())

			// assert
			if err != nil {
				t.Fatal(err)
			}
			if got != p {
				t.Errorf("want %v, got %v", p.Cut(), got.Cut())
			}
		})
	}
}

func TestPlanFormat_shouldListTheStagesAfterACommentWithTheCut(t *testing.T) {
	// execute
	got := string(stage.PlanOf(stage.CutTypeScriptAndJSDuck).Format())

	// assert
	want := "# cut: typescript+jsduck (formal-plan.md 3.4)\n1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25 26 27 28 42\n"
	if got != want {
		t.Errorf("want %q, got %q", want, got)
	}
}

func TestParsePlan_shouldAcceptCommentsAndAnyWhiteSpace(t *testing.T) {
	// setup
	var b strings.Builder
	b.WriteString("# written by hand\n")
	for _, k := range stage.PlanOf(stage.CutTypeScript).Stages() {
		b.WriteString(" \t")
		b.WriteString(strings.Repeat(" ", k%3))
		b.WriteString(strconv.Itoa(k))
		if k%7 == 0 {
			b.WriteString(" # a comment\n")
		}
	}

	// execute
	got, err := stage.ParsePlan([]byte(b.String()))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if got.Cut() != stage.CutTypeScript {
		t.Errorf("want the TypeScript cut, got %v", got.Cut())
	}
}

func TestParsePlan_shouldRejectASequenceThatIsNotACutOfFormalPlan34(t *testing.T) {
	testCases := map[string]string{
		"empty":                       "",
		"only a comment":              "# nothing\n",
		"not a number":                "1 2 x",
		"stages out of order":         "2 1",
		"a school cut at its middle":  join(append(seq(1, 30), 42, 43)),
		"the deletion without JSDuck": join(append(seq(1, 28), 42, 43)),
		"JSDuck without the deletion": join(append(seq(1, 32), 42)),
		"no mode stage":               join(seq(1, 41)),
		"a stage twice":               join(append(seq(1, 43), 43)),
	}

	for name, text := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			_, err := stage.ParsePlan([]byte(text))

			// assert
			if err == nil {
				t.Error("want an error")
			}
		})
	}
}

func join(ks []int) string {
	var parts []string
	for _, k := range ks {
		parts = append(parts, strconv.Itoa(k))
	}
	return strings.Join(parts, " ")
}

func TestLoadPlan_shouldReadAFile(t *testing.T) {
	// setup
	path := filepath.Join(t.TempDir(), stage.PlanFile)
	if err := os.WriteFile(path, stage.PlanOf(stage.CutTypeScript).Format(), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	got, err := stage.LoadPlan(path)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if got.Cut() != stage.CutTypeScript {
		t.Errorf("want the TypeScript cut, got %v", got.Cut())
	}
}

func TestLoadPlan_shouldFailOnAMissingFile(t *testing.T) {
	// execute
	_, err := stage.LoadPlan(filepath.Join(t.TempDir(), "absent"))

	// assert
	if err == nil {
		t.Error("want an error")
	}
}

func TestLoadPlan_shouldGiveTheFullPlanForAnEmptyPath(t *testing.T) {
	// execute
	got, err := stage.LoadPlan("")

	// assert
	if err != nil || got != stage.Full {
		t.Errorf("want the full plan, got %v, %v", got.Cut(), err)
	}
}

func TestRecordPlan_shouldReadThePlanOfARecord(t *testing.T) {
	// setup
	rec := t.TempDir()
	if err := os.WriteFile(filepath.Join(rec, stage.PlanFile), stage.PlanOf(stage.CutTypeScriptAndJSDuck).Format(), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	got, err := stage.RecordPlan(rec)

	// assert
	if err != nil || got.Cut() != stage.CutTypeScriptAndJSDuck {
		t.Errorf("want the cut of the record, got %v, %v", got.Cut(), err)
	}
}

func TestRecordPlan_shouldGiveTheFullPlanForARecordWithoutAPlan(t *testing.T) {
	// Records made before plans were recorded ran every stage.

	// execute
	got, err := stage.RecordPlan(t.TempDir())

	// assert
	if err != nil || got != stage.Full {
		t.Errorf("want the full plan, got %v, %v", got.Cut(), err)
	}
}

func TestRecordPlan_shouldFailOnABadPlan(t *testing.T) {
	// setup
	rec := t.TempDir()
	if err := os.WriteFile(filepath.Join(rec, stage.PlanFile), []byte("1 2 3"), 0o644); err != nil {
		t.Fatal(err)
	}

	// execute
	_, err := stage.RecordPlan(rec)

	// assert
	if err == nil {
		t.Error("want an error")
	}
}

func TestCutString_shouldNameTheCuts(t *testing.T) {
	// assert
	got := []string{stage.NoCut.String(), stage.CutTypeScript.String(), stage.CutTypeScriptAndJSDuck.String()}
	want := []string{"none", "typescript", "typescript+jsduck"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("want %v, got %v", want, got)
	}
}

func TestPlanRequest_shouldBeTheRequestOfEveryStageButTheModeStageAfterACut(t *testing.T) {
	p := stage.PlanOf(stage.CutTypeScript)
	for _, k := range p.Stages() {
		for _, tau := range []stage.RequestType{stage.TypeA, stage.TypeB, stage.TypeC} {
			// execute
			got := p.Request(tau, k)

			// assert
			if k != stage.Mode && got != stage.Request(tau, k) {
				t.Errorf("stage %d type %d differs from the full plan", k, tau)
			}
			if k == stage.Mode && got == stage.Request(tau, k) {
				t.Errorf("stage %d type %d is that of the full plan", k, tau)
			}
		}
	}
}

func TestPlanRequest_shouldNameOnlyTheModesOfTheDialectsLeft(t *testing.T) {
	for _, c := range []stage.Cut{stage.CutTypeScript, stage.CutTypeScriptAndJSDuck} {
		p := stage.PlanOf(c)
		for _, tau := range []stage.RequestType{stage.TypeA, stage.TypeB, stage.TypeC} {
			// execute
			got := p.Request(tau, stage.Mode)

			// assert
			if strings.Contains(got, "typescript") || strings.Contains(got, "TypeScript") {
				t.Errorf("%v type %d names TypeScript: %q", c, tau, got)
			}
			if !strings.Contains(got, "`jsdoc`") || !strings.Contains(got, "`closure`") {
				t.Errorf("%v type %d lacks a mode: %q", c, tau, got)
			}
		}
	}
}

func TestPlanRequest_shouldPanicOutsideThePlan(t *testing.T) {
	// assert
	defer func() {
		if recover() == nil {
			t.Error("want a panic")
		}
	}()

	// execute
	stage.PlanOf(stage.CutTypeScriptAndJSDuck).Request(stage.TypeA, stage.Deletion)
}
