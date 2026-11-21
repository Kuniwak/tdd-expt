package compliance_test

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
)

var (
	body  = compliance.Event{Kind: compliance.BodyChange}
	green = compliance.Event{Kind: compliance.Run, Green: true}
	red   = compliance.Event{Kind: compliance.Run, Green: false}
)

func tests(names ...string) compliance.Event {
	return compliance.Event{Kind: compliance.TestChange, Tests: names}
}

func TestTestFirstRate(t *testing.T) {
	testCases := map[string]struct {
		events []compliance.Event
		want   float64
	}{
		"test, red, body, green is test-first": {
			events: []compliance.Event{tests("a"), red, body, green},
			want:   1,
		},
		"body, test, green is behavioral but not test-first": {
			events: []compliance.Event{body, tests("a"), green},
			want:   0,
		},
		"refactoring episodes do not count": {
			events: []compliance.Event{tests("a"), body, green, body, green},
			want:   1,
		},
		"half of the behavioral episodes are test-first": {
			events: []compliance.Event{tests("a"), body, green, body, tests("a", "b"), green},
			want:   0.5,
		},
		"no behavioral episode gives zero": {
			events: []compliance.Event{body, body},
			want:   0,
		},
		"without green runs, each body change closes an episode": {
			events: []compliance.Event{tests("a"), body, body, tests("a", "b")},
			want:   0.5,
		},
		"changing a test without changing the set still counts before green": {
			events: []compliance.Event{body, green, tests("a"), body, tests("b"), green},
			want:   1,
		},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := compliance.TestFirstRate(compliance.Episodes(tc.events))

			// assert
			if got != tc.want {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}

func TestEpisodes_shouldRecordRedRuns(t *testing.T) {
	// execute
	got := compliance.Episodes([]compliance.Event{tests("a"), red, body, green})

	// assert
	if len(got) != 2 || !got[0].Red || !got[0].TestFirst {
		t.Errorf("want a red test-first episode first, got %+v", got)
	}
}
