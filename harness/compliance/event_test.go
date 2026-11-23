package compliance_test

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
)

// snap builds an observed snapshot: t marks a test change, agreed lists the
// inputs of S whose result agrees with the requirement; callable false means
// parse could not be called (or timed out).
func snap(t bool, callable bool, agreed ...string) compliance.Observed {
	set := map[string]bool{}
	for _, a := range agreed {
		set[a] = true
	}
	return compliance.Observed{TestChange: t, Callable: callable, Agreed: set}
}

func TestClassify(t *testing.T) {
	none := map[string]bool{}
	testCases := map[string]struct {
		baseline map[string]bool
		window   []compliance.Observed
		want     compliance.Class
	}{
		"test, then implementation":    {none, []compliance.Observed{snap(true, true), snap(false, true, "x")}, compliance.TestFirst},
		"implementation, then test":    {none, []compliance.Observed{snap(false, true, "x"), snap(true, true, "x")}, compliance.NotTestFirst},
		"both in one tool call":        {none, []compliance.Observed{snap(true, true, "x")}, compliance.DeemedTestFirst},
		"refactoring, test, extension": {none, []compliance.Observed{snap(false, true), snap(true, true), snap(false, true, "x")}, compliance.TestFirst},
		"refactoring drops an agreed input, test, implementation": {map[string]bool{"y": true},
			[]compliance.Observed{snap(false, true), snap(true, true), snap(false, true, "y", "x")}, compliance.TestFirst},
		"restoring an agreement a refactoring broke is not a gain": {map[string]bool{"y": true},
			[]compliance.Observed{snap(false, true), snap(false, true, "y"), snap(true, true, "y"), snap(false, true, "y", "x")}, compliance.TestFirst},
		"uncallable snapshot is skipped": {none, []compliance.Observed{snap(false, false), snap(true, true), snap(false, true, "x")}, compliance.TestFirst},
		"fixing a load error is not a gain": {map[string]bool{"x": true},
			[]compliance.Observed{snap(false, false), snap(true, true, "x"), snap(false, true, "x", "z")}, compliance.TestFirst},
		"already agreed (preemptive)":   {map[string]bool{"x": true}, []compliance.Observed{snap(true, true, "x")}, compliance.NoImplementation},
		"no gain before the stage ends": {none, []compliance.Observed{snap(true, true), snap(false, true)}, compliance.NoImplementation},
		"empty window":                  {none, nil, compliance.NoImplementation},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := compliance.Classify(tc.baseline, tc.window)

			// assert
			if got != tc.want {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}

func TestRates(t *testing.T) {
	// setup: 2 test-first, 1 deemed, 1 not, 1 without implementation point
	classes := []compliance.Class{compliance.TestFirst, compliance.TestFirst, compliance.DeemedTestFirst, compliance.NotTestFirst, compliance.NoImplementation}

	// execute
	plus, minus := compliance.Rates(classes)

	// assert: denominators exclude NoImplementation (assumption G16)
	if plus != 0.75 || minus != 0.5 {
		t.Errorf("want rho+ 0.75 and rho- 0.5, got %v and %v", plus, minus)
	}
	if p, m := compliance.Rates(nil); p != 0 || m != 0 {
		t.Errorf("want 0 without judged events, got %v %v", p, m)
	}
}

func TestClassifyEvent_shouldTellTestLastFromNoTest(t *testing.T) {
	none := map[string]bool{}
	testCases := map[string]struct {
		after    []compliance.Observed
		class    compliance.Class
		testLast bool
	}{
		"test after the point at the stage": {[]compliance.Observed{snap(false, true, "x"), snap(false, true, "x"), snap(true, true, "x")}, compliance.NotTestFirst, true},
		"no test after the point":           {[]compliance.Observed{snap(false, true, "x"), snap(false, true, "x")}, compliance.NotTestFirst, false},
		"test-first is never test-last":     {[]compliance.Observed{snap(true, true), snap(false, true, "x"), snap(true, true, "x")}, compliance.TestFirst, false},
		"deemed is never test-last":         {[]compliance.Observed{snap(true, true, "x"), snap(true, true, "x")}, compliance.DeemedTestFirst, false},
		"no point, no test-last":            {[]compliance.Observed{snap(false, true), snap(true, true)}, compliance.NoImplementation, false},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := compliance.ClassifyEvent(none, tc.after)

			// assert
			if got.Class != tc.class || got.TestLast != tc.testLast {
				t.Errorf("want %v test-last %v, got %+v", tc.class, tc.testLast, got)
			}
		})
	}
}
