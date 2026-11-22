package oracle_test

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/oracle"
)

// shell returns a spec running the script with sh, a short timeout, an empty
// environment, and stderr discarded.
func shell(script string) oracle.Spec {
	return oracle.Spec{
		Name:    "sh",
		Args:    []string{"-c", script},
		Env:     []string{},
		Stderr:  io.Discard,
		Timeout: 500 * time.Millisecond,
	}
}

// fakeServer accepts exactly the input "yes" and reports an error for "boom".
var fakeServer = shell(`while IFS= read -r l; do
  case "$l" in
    '"yes"') echo "{\"input\":$l,\"accepted\":true}" ;;
    '"boom"') echo "{\"input\":$l,\"error\":\"exploded\"}" ;;
    *) echo "{\"input\":$l,\"accepted\":false}" ;;
  esac
done`)

func TestProcess_Ask(t *testing.T) {
	testCases := map[string]struct {
		input string
		want  bool
	}{
		"accepted input": {input: "yes", want: true},
		"rejected input": {input: "no", want: false},
	}

	// setup
	p, err := oracle.Start(fakeServer)
	if err != nil {
		t.Fatal(err)
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got, err := p.Ask(tc.input)

			// assert
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}

	// teardown
	if err := p.Close(); err != nil {
		t.Error(err)
	}
}

func TestProcess_Ask_shouldFailWhenTheServerFails(t *testing.T) {
	testCases := map[string]struct {
		spec  oracle.Spec
		input string
	}{
		"server reports an error":  {spec: fakeServer, input: "boom"},
		"server hangs":             {spec: shell("read l; sleep 100"), input: "yes"},
		"server exits":             {spec: shell("exit 0"), input: "yes"},
		"server answers garbage":   {spec: shell("read l; echo nope"), input: "yes"},
		"server omits the verdict": {spec: shell("read l; echo '{}'"), input: "yes"},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// setup
			p, err := oracle.Start(tc.spec)
			if err != nil {
				t.Fatal(err)
			}

			// execute
			_, err = p.Ask(tc.input)

			// assert
			if err == nil {
				t.Error("want an error, got none")
			}

			// teardown
			_ = p.Close()
		})
	}
}

func TestProcess_Ask_shouldReportATimeoutAsSuch(t *testing.T) {
	// setup
	p, err := oracle.Start(shell("read l; sleep 100"))
	if err != nil {
		t.Fatal(err)
	}

	// execute
	_, err = p.Ask("yes")

	// assert
	if err == nil || !strings.Contains(err.Error(), "no answer within 500ms") {
		t.Errorf("want a timeout error, got %v", err)
	}

	// teardown
	_ = p.Close()
}

func TestStart_shouldRejectAnIncompleteSpec(t *testing.T) {
	testCases := map[string]func(*oracle.Spec){
		"no environment": func(s *oracle.Spec) { s.Env = nil },
		"no stderr":      func(s *oracle.Spec) { s.Stderr = nil },
		"no timeout":     func(s *oracle.Spec) { s.Timeout = 0 },
	}

	for name, breakSpec := range testCases {
		t.Run(name, func(t *testing.T) {
			// setup
			spec := shell("cat")
			breakSpec(&spec)

			// execute
			_, err := oracle.Start(spec)

			// assert
			if err == nil {
				t.Error("want an error, got none")
			}
		})
	}
}
