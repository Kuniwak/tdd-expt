package compliance

import (
	"bufio"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Call is one tool call of the transcript with its result.
type Call struct {
	ID      string
	Name    string
	Command string // the Bash command, if any
	Result  string
	IsError bool
}

// ReadTranscript reads the tool calls of a stream-json transcript in order.
func ReadTranscript(file string) ([]Call, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var calls []Call
	index := map[string]int{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		var e struct {
			Type            string  `json:"type"`
			ParentToolUseID *string `json:"parent_tool_use_id"`
			Message         struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		var blocks []struct {
			Type      string          `json:"type"`
			ID        string          `json:"id"`
			Name      string          `json:"name"`
			Input     json.RawMessage `json:"input"`
			ToolUseID string          `json:"tool_use_id"`
			Content   json.RawMessage `json:"content"`
			IsError   bool            `json:"is_error"`
		}
		if json.Unmarshal(e.Message.Content, &blocks) != nil {
			continue
		}
		for _, b := range blocks {
			switch {
			case e.Type == "assistant" && b.Type == "tool_use":
				var in struct {
					Command string `json:"command"`
				}
				_ = json.Unmarshal(b.Input, &in)
				index[b.ID] = len(calls)
				calls = append(calls, Call{ID: b.ID, Name: b.Name, Command: in.Command})
			case e.Type == "user" && b.Type == "tool_result":
				if i, ok := index[b.ToolUseID]; ok {
					calls[i].Result, calls[i].IsError = resultText(b.Content), b.IsError
				}
			}
		}
	}
	return calls, sc.Err()
}

func resultText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Text string `json:"text"`
	}
	_ = json.Unmarshal(raw, &parts)
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Text)
	}
	return b.String()
}

var (
	testFile   = regexp.MustCompile(`(^|/)(tests?|__tests__)/|[._](test|spec)\.[cm]?[jt]sx?$`)
	codeFile   = regexp.MustCompile(`\.[cm]?[jt]sx?$`)
	configFile = regexp.MustCompile(`(^|/)[^/]*\.config\.[cm]?[jt]s$|\.d\.ts$`)
	testRun    = regexp.MustCompile(`\b(node\b[^|;&]*--test|vitest|jest|mocha|ava\b|tap\b|npm\s+(run\s+)?test|bun\s+test|deno\s+test|tsx\s+--test)`)
	failures   = regexp.MustCompile(`(?i)(#\s*fail\s+[1-9]|\b[1-9]\d*\s+(failed|failing|failures?)\b|\bnot ok\b|Tests?:\s+[1-9]\d*\s+failed)`)
	testCase   = regexp.MustCompile(`\b(?:it|test)(?:\.(?:only|skip|todo))?\s*\(\s*(?:'((?:\\.|[^'\\])*)'|"((?:\\.|[^"\\])*)"|` + "`((?:\\\\.|[^`\\\\])*)`)")
)

// IsTestFile reports whether a path holds test cases.
func IsTestFile(p string) bool {
	return codeFile.MatchString(p) && testFile.MatchString(p) && !strings.Contains(p, "node_modules/")
}

// IsBodyFile reports whether a path holds body code: code that is not a test,
// a configuration, or a declaration file.
func IsBodyFile(p string) bool {
	return codeFile.MatchString(p) && !IsTestFile(p) && !configFile.MatchString(p) && !strings.Contains(p, "node_modules/")
}

// IsTestRun reports whether a shell command runs a test runner.
func IsTestRun(command string) bool { return testRun.MatchString(command) }

// IsGreen reports whether a test run passed every test.
func IsGreen(c Call) bool { return !c.IsError && !failures.MatchString(c.Result) }

// TestCases returns the names of the test cases in a test file's source.
func TestCases(file, source string) []string {
	var out []string
	for _, m := range testCase.FindAllStringSubmatch(source, -1) {
		out = append(out, file+"\x00"+m[1]+m[2]+m[3])
	}
	return out
}

// Snapshots reads the snapshot repository written by the hook: one commit
// per tool call, with the tool call id first in the message.
type Snapshots struct{ GitDir string }

func (s Snapshots) git(args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"--git-dir", s.GitDir}, args...)...).Output()
	return string(out), err
}

// Commits maps tool call ids to their snapshot commits.
func (s Snapshots) Commits() (map[string]string, error) {
	out, err := s.git("log", "--format=%H %s")
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 {
			m[f[1]] = f[0]
		}
	}
	return m, nil
}

// Changed returns the paths a commit changed.
func (s Snapshots) Changed(commit string) ([]string, error) {
	out, err := s.git("diff-tree", "--root", "--no-commit-id", "--name-only", "-r", commit)
	return strings.Fields(out), err
}

// Tests returns the test cases present at a commit.
func (s Snapshots) Tests(commit string) ([]string, error) {
	out, err := s.git("ls-tree", "-r", "--name-only", commit)
	if err != nil {
		return nil, err
	}
	var all []string
	for _, p := range strings.Fields(out) {
		if !IsTestFile(p) {
			continue
		}
		src, err := s.git("show", commit+":"+p)
		if err != nil {
			return nil, err
		}
		all = append(all, TestCases(path.Clean(p), src)...)
	}
	return all, nil
}

// Extract turns a trial's tool calls and snapshots into events: each tool
// call that changed body code or test files, and each test run.
func Extract(calls []Call, s Snapshots) ([]Event, error) {
	commits, err := s.Commits()
	if err != nil {
		return nil, err
	}
	var events []Event
	for _, c := range calls {
		if commit, ok := commits[c.ID]; ok {
			changed, err := s.Changed(commit)
			if err != nil {
				return nil, err
			}
			var body, tests bool
			for _, p := range changed {
				body = body || IsBodyFile(p)
				tests = tests || IsTestFile(p)
			}
			if tests {
				set, err := s.Tests(commit)
				if err != nil {
					return nil, err
				}
				events = append(events, Event{Kind: TestChange, Tests: set})
			}
			if body {
				events = append(events, Event{Kind: BodyChange})
			}
		}
		if c.Name == "Bash" && IsTestRun(c.Command) {
			events = append(events, Event{Kind: Run, Green: IsGreen(c)})
		}
	}
	return events, nil
}

var typescriptImport = regexp.MustCompile(`(from\s+|require\(\s*|import\(\s*)['"]typescript['"]`)

// ImportsTypeScript reports whether the body code under dir loads the
// typescript package (formal-plan.md 3.6: such trials are marked).
func ImportsTypeScript(dir string) (bool, error) {
	found := false
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == ".git") {
			return filepath.SkipDir
		}
		rel, _ := filepath.Rel(dir, p)
		if d.IsDir() || !IsBodyFile(filepath.ToSlash(rel)) {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		found = found || typescriptImport.Match(b)
		return nil
	})
	return found, err
}
