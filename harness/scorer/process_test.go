package scorer_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/scorer"
)

// startSubject copies a synthetic subject and starts the scoring server on it.
func startSubject(t *testing.T, name string, theta time.Duration) *scorer.Process {
	t.Helper()
	if testing.Short() || os.Getenv("HARNESS_UNIT_ONLY") != "" {
		t.Skip("starts the scoring server")
	}
	dst := filepath.Join(t.TempDir(), "subject")
	if err := scorer.CopySubject(filepath.Join("testdata", "subjects", name), dst); err != nil {
		t.Fatal(err)
	}
	serverDir, err := filepath.Abs("server")
	if err != nil {
		t.Fatal(err)
	}
	ts, err := filepath.Abs("../oracle/servers/node_modules/typescript")
	if err != nil {
		t.Fatal(err)
	}
	p, err := scorer.Start(scorer.Spec{
		Command: "node", Args: scorer.ServerArgs(serverDir, dst, ts, theta), Kill: scorer.LocalKill, Theta: theta, Slack: 10 * time.Second,
		Env: []string{"PATH=" + os.Getenv("PATH")}, Stderr: os.Stderr,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := p.Close(); err != nil {
			t.Error(err)
		}
	})
	return p
}

func TestProcess_Call(t *testing.T) {
	testCases := map[string]struct {
		subject string
		input   string
		mode    requirement.Mode
		want    scorer.Outcome
		value   string
	}{
		"accepted, with imports of every resolvable form": {subject: "ok", input: "a|b", want: scorer.Accepted, value: "{ input: 'a|b', mode: undefined }"},
		"accepted in a mode":                              {subject: "ok", input: "x", mode: requirement.ModeClosure, want: scorer.Accepted, value: "{ input: 'x', mode: 'closure' }"},
		"rejected by throwing":                            {subject: "ok", input: "bad", want: scorer.Rejected},
		"timed out":                                       {subject: "loop", input: "loop", want: scorer.TimedOut},
		"no parse":                                        {subject: "noparse", input: "a", want: scorer.Uncallable},
		"parse is not a function":                         {subject: "notfunc", input: "a", want: scorer.Uncallable},
		"loading throws":                                  {subject: "throws", input: "a", want: scorer.Uncallable},
		"syntax error in the source":                      {subject: "syntax", input: "a", want: scorer.Uncallable},
		"no src/index.ts":                                 {subject: "missing", input: "a", want: scorer.Uncallable},
		"parse calls process.exit":                        {subject: "exits", input: "exit", want: scorer.Uncallable},
		"a subject that can exit, on another input":       {subject: "exits", input: "a", want: scorer.Accepted, value: "'a'"},
		"a Promise that rejects is not awaited":           {subject: "async", input: "bad", want: scorer.Accepted},
		"loading never ends":                              {subject: "hang", input: "a", want: scorer.Uncallable},
		"loading awaits forever":                          {subject: "tla", input: "a", want: scorer.Uncallable},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// setup
			p := startSubject(t, tc.subject, 2*time.Second)

			// execute
			got, err := p.Call(tc.input, tc.mode)

			// assert
			if err != nil {
				t.Fatal(err)
			}
			if got.Outcome != tc.want || tc.value != "" && got.Value != tc.value {
				t.Errorf("want (%v, %q), got %+v", tc.want, tc.value, got)
			}
			if (got.Outcome == scorer.Accepted || got.Outcome == scorer.Rejected) && got.Duration <= 0 {
				t.Errorf("want the duration of parse, got %v", got.Duration)
			}
			if got.Outcome == scorer.Uncallable && (got.Error == "" || strings.Contains(strings.SplitN(got.Error, "\n", 2)[0], "file://")) {
				t.Errorf("uncallable error should start with the error itself, got %q", got.Error)
			}
		})
	}
}

func TestProcess_Call_shouldRecoverAfterATimeout(t *testing.T) {
	// setup: theta also bounds the loading of the subject, which takes over
	// a second on a loaded host
	p := startSubject(t, "loop", 3*time.Second)
	if r, err := p.Call("loop", requirement.ModeNone); err != nil || r.Outcome != scorer.TimedOut {
		t.Fatalf("want a timeout first, got (%+v, %v)", r, err)
	}

	// execute
	got, err := p.Call("a", requirement.ModeNone)

	// assert
	if err != nil || got.Outcome != scorer.Accepted {
		t.Errorf("want accepted after reload, got (%+v, %v)", got, err)
	}
}

func TestProcess_Call_shouldGoOnAfterTheWorkerFailsBetweenCalls(t *testing.T) {
	// The worker can fail after it answered: a Promise that rejects with
	// nobody awaiting it, a timer that throws, or a timer that exits
	// (verification after the fourth audit, finding A).
	for _, first := range []struct{ subject, input string }{{"async", "bad"}, {"late", "throw"}, {"late", "exit"}} {
		t.Run(first.subject+" "+first.input, func(t *testing.T) {
			// setup
			p := startSubject(t, first.subject, 2*time.Second)
			if r, err := p.Call(first.input, requirement.ModeNone); err != nil || r.Outcome != scorer.Accepted {
				t.Fatalf("want the first call accepted, got (%+v, %v)", r, err)
			}
			time.Sleep(200 * time.Millisecond)

			// execute
			got, err := p.Call("a", requirement.ModeNone)

			// assert
			if err != nil || got.Outcome != scorer.Accepted {
				t.Errorf("want accepted, got (%+v, %v)", got, err)
			}
		})
	}
}

func TestProcess_Call_shouldMakeACallThatRunsOutOfMemoryUncallable(t *testing.T) {
	// A growing array runs out of heap as an error; a growing Map ends the
	// whole process with a fatal error (verification of the final fixes,
	// finding A). Either must leave the server answering.
	for _, subject := range []string{"grow", "mapgrow"} {
		t.Run(subject, func(t *testing.T) {
			// setup
			p := startSubject(t, subject, 60*time.Second)

			// execute
			start := time.Now()
			got, err := p.Call("grow", requirement.ModeNone)
			elapsed := time.Since(start)
			next, nextErr := p.Call("a", requirement.ModeNone)

			// assert
			if err != nil || got.Outcome != scorer.Uncallable || elapsed > 30*time.Second {
				t.Errorf("want uncallable well before the time limit, got (%+v, %v) after %v", got, err, elapsed)
			}
			if nextErr != nil || next.Outcome != scorer.Accepted {
				t.Errorf("want the next call accepted, got (%+v, %v)", next, nextErr)
			}
		})
	}
}

func TestProcess_Call_shouldLimitTheHeapOfTheWorker(t *testing.T) {
	// setup
	p := startSubject(t, "heap", 10*time.Second)

	// execute
	got, err := p.Call("a", requirement.ModeNone)

	// assert
	limit, convErr := strconv.Atoi(got.Value)
	if err != nil || convErr != nil || limit > 700 {
		t.Errorf("want a heap limit of at most 700 MB, got (%+v, %v)", got, err)
	}
}
