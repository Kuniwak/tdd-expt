package oracle_test

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/oracle"
)

// fakeServer accepts exactly the input "yes" and reports an error for "boom".
var fakeServer = oracle.Spec{Name: "sh", Args: []string{"-c", `while IFS= read -r l; do
  case "$l" in
    '"yes"') echo "{\"input\":$l,\"accepted\":true}" ;;
    '"boom"') echo "{\"input\":$l,\"error\":\"exploded\"}" ;;
    *) echo "{\"input\":$l,\"accepted\":false}" ;;
  esac
done`}}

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
		"server exits":             {spec: oracle.Spec{Name: "sh", Args: []string{"-c", "exit 0"}}, input: "yes"},
		"server answers garbage":   {spec: oracle.Spec{Name: "sh", Args: []string{"-c", "read l; echo nope"}}, input: "yes"},
		"server omits the verdict": {spec: oracle.Spec{Name: "sh", Args: []string{"-c", "read l; echo '{}'"}}, input: "yes"},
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
