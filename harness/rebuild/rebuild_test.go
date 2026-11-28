package rebuild

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestActions_shouldListTheChangesInOrderAndMarkFailedOnes(t *testing.T) {
	// setup: a Write, a Read (not a change), a Bash with a timeout and an
	// Edit whose result is an error.
	transcript := strings.Join([]string{
		`{"type":"system","subtype":"init","cwd":"/home/dev/work"}`,
		`{"type":"assistant","timestamp":"2026-11-28T18:46:54.912Z","message":{"content":[{"type":"text","text":"x"},{"type":"tool_use","id":"a","name":"Write","input":{"file_path":"/home/dev/work/test/p.test.ts","content":"one"}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"a","is_error":false}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"b","name":"Read","input":{"file_path":"/home/dev/work/src/index.ts"}},{"type":"tool_use","id":"c","name":"Bash","input":{"command":"npm install -D vitest","timeout":300000}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"b"},{"type":"tool_result","tool_use_id":"c","is_error":true}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"d","name":"Edit","input":{"file_path":"/home/dev/work/test/p.test.ts","old_string":"x","new_string":"y","replace_all":false}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"d","is_error":true}]}}`,
	}, "\n")

	// execute
	got, start, err := Actions(strings.NewReader(transcript))

	// assert
	if err != nil {
		t.Fatal(err)
	}
	want := []Action{
		{Kind: Write, Path: "/home/dev/work/test/p.test.ts", Content: "one"},
		{Kind: Bash, Command: "npm install -D vitest", Timeout: 300 * time.Second, Failed: true},
		{Kind: Edit, Path: "/home/dev/work/test/p.test.ts", Old: "x", New: "y", Failed: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("want %+v, got %+v", want, got)
	}
	if start != time.Date(2026, 11, 28, 18, 46, 54, 912e6, time.UTC) {
		t.Errorf("want the first timestamp, got %v", start)
	}
}

func TestApply_shouldReplaceAsTheEditToolDoes(t *testing.T) {
	testCases := map[string]struct {
		in   string
		a    Action
		want string
		ok   bool
	}{
		"one":       {"a-b-a", Action{Kind: Edit, Old: "b", New: "c"}, "a-c-a", true},
		"all":       {"a-b-a", Action{Kind: Edit, Old: "a", New: "z", ReplaceAll: true}, "z-b-z", true},
		"missing":   {"a-b-a", Action{Kind: Edit, Old: "q", New: "z"}, "", false},
		"ambiguous": {"a-b-a", Action{Kind: Edit, Old: "a", New: "z"}, "", false},
		// The Edit tool also matches a non-ASCII character written as a
		// \u escape in the file, and keeps the file's form (pilot c).
		"escaped": {`ng('_\u3000#m', /M/);`, Action{Kind: Edit, Old: "ng('_\u3000#m', /M/);", New: "ng('_\u3000#m', /I/);"}, `ng('_\u3000#m', /I/);`, true},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got, err := Apply(tc.in, tc.a)

			// assert
			if (err == nil) != tc.ok || got != tc.want {
				t.Errorf("want %q (ok %v), got %q (%v)", tc.want, tc.ok, got, err)
			}
		})
	}
}

type fakeBox struct {
	files map[string]string
	log   []string
}

func (b *fakeBox) Run(cmd string, timeout time.Duration, env []string) {
	b.log = append(b.log, "run "+cmd+" "+timeout.String()+" "+strings.Join(env, ","))
}
func (b *fakeBox) Read(rel string) (string, error) { return b.files[rel], nil }
func (b *fakeBox) Put(rel, content string) error {
	b.files[rel] = content
	b.log = append(b.log, "put "+rel)
	return nil
}

func TestReplay_shouldReplayTheChangesInOrderSkippingFailedEdits(t *testing.T) {
	// setup
	box := &fakeBox{files: map[string]string{}}
	start := time.Date(2026, 11, 28, 18, 46, 54, 0, time.UTC)
	actions := []Action{
		{Kind: Write, Path: "/home/dev/work/test/p.test.ts", Content: "a-b"},
		{Kind: Bash, Command: "npm install -D vitest", Failed: true},
		{Kind: Edit, Path: "/home/dev/work/test/p.test.ts", Old: "b", New: "c"},
		{Kind: Write, Path: "/home/dev/work/x.ts", Content: "never", Failed: true},
	}

	// execute
	err := Replay(box, actions, start)

	// assert: a failed Bash still ran (its effects may be partial), with
	// npm pinned to the transcript's time and the default timeout.
	if err != nil {
		t.Fatal(err)
	}
	wantLog := []string{"put test/p.test.ts", "run npm install -D vitest 2m0s npm_config_before=2026-11-28T18:46:54Z", "put test/p.test.ts"}
	if !reflect.DeepEqual(box.log, wantLog) || box.files["test/p.test.ts"] != "a-c" || len(box.files) != 1 {
		t.Errorf("want %v and a-c, got %v and %v", wantLog, box.log, box.files)
	}
}

func TestReplay_shouldRefuseAPathOutsideTheWorkDirectory(t *testing.T) {
	// execute
	err := Replay(&fakeBox{files: map[string]string{}}, []Action{{Kind: Write, Path: "/etc/x", Content: "x"}}, time.Time{})

	// assert
	if err == nil {
		t.Error("want an error")
	}
}
