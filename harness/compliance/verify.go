package compliance

import (
	"encoding/json"
	"math"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/env"
)

// Run is what a Bash tool call ran, for the granularity of DR-106 metric 6
// (assumption G63).
type Run int

const (
	// NoRun: the call ran neither tests nor a check.
	NoRun Run = iota
	// CheckRun: a script that calls parse, outside a test runner (the check
	// scripts of formal-plan.md 2.6, DR-097).
	CheckRun
	// TestRun: a test runner, or a test file run directly.
	TestRun
)

func (r Run) String() string { return [...]string{"none", "check", "test"}[r] }

// Files reads a file of the work directory as it was at the time of a call,
// by its path relative to the work directory (or absolute, outside it).
type Files func(path string) (string, bool)

// ClassifyCommand tells whether a Bash command ran tests or a check script
// (assumption G63). A command runs tests when one of its simple commands
// runs a test runner (vitest, jest, mocha, ava, tap, node --test, bun test,
// deno test), a package script that does, or a test file directly. It runs a
// check when it runs JavaScript or TypeScript code (a script file, inline
// code, or code from standard input) that mentions parse. Tests win over a
// check in one command.
func ClassifyCommand(command string, files Files) Run {
	return classifyCommand(command, files, 0)
}

// maxScriptDepth bounds package scripts that run other package scripts.
const maxScriptDepth = 3

func classifyCommand(command string, files Files, depth int) Run {
	out := NoRun
	for _, c := range splitShell(command) {
		out = max(out, classifySimple(c, command, files, depth))
	}
	return out
}

var testRunners = map[string]bool{"vitest": true, "jest": true, "mocha": true, "ava": true, "tap": true}

var runtimes = map[string]bool{"node": true, "tsx": true, "ts-node": true, "ts-node-esm": true, "bun": true, "deno": true}

func classifySimple(c simpleCommand, whole string, files Files, depth int) Run {
	words := unwrap(c.words)
	if len(words) == 0 {
		return NoRun
	}
	prog, args := path.Base(words[0]), words[1:]
	switch {
	case testRunners[prog]:
		return TestRun
	case prog == "npm":
		if len(args) > 0 && (args[0] == "test" || args[0] == "t" || args[0] == "tst") {
			return runScript("test", files, depth)
		}
		if len(args) > 0 && (args[0] == "run" || args[0] == "run-script") {
			if name := firstOperand(args[1:]); name != "" {
				return runScript(name, files, depth)
			}
		}
		return NoRun
	case prog == "pnpm" || prog == "yarn":
		if len(args) > 0 && (args[0] == "run" || args[0] == "run-script") {
			args = args[1:]
		}
		name := firstOperand(args)
		if name == "" {
			return NoRun
		}
		if _, ok := scripts(files)[name]; ok {
			return runScript(name, files, depth)
		}
		return classifySimple(simpleCommand{words: args, stdin: c.stdin}, whole, files, depth)
	case prog == "bun" && len(args) > 0 && args[0] == "test", prog == "deno" && len(args) > 0 && args[0] == "test":
		return TestRun
	case prog == "bun" && len(args) > 0 && args[0] == "run":
		if name := firstOperand(args[1:]); name != "" {
			if _, ok := scripts(files)[name]; ok {
				return runScript(name, files, depth)
			}
		}
		return runCode(args[1:], c.stdin, whole, files)
	case prog == "deno" && len(args) > 0 && args[0] == "run":
		return runCode(args[1:], c.stdin, whole, files)
	case runtimes[prog]:
		return runCode(args, c.stdin, whole, files)
	}
	return NoRun
}

// runScript classifies the package script name of package.json.
func runScript(name string, files Files, depth int) Run {
	s, ok := scripts(files)[name]
	if !ok || depth >= maxScriptDepth {
		return NoRun
	}
	return classifyCommand(s, files, depth+1)
}

func scripts(files Files) map[string]string {
	b, ok := files("package.json")
	if !ok {
		return nil
	}
	var pj struct {
		Scripts map[string]string `json:"scripts"`
	}
	_ = json.Unmarshal([]byte(b), &pj)
	return pj.Scripts
}

// firstOperand is the first word that is not an option.
func firstOperand(words []string) string {
	for _, w := range words {
		if !strings.HasPrefix(w, "-") {
			return w
		}
	}
	return ""
}

// valued are runtime options that take the next word as their value.
var valued = map[string]bool{"-r": true, "--require": true, "--import": true, "--loader": true, "--experimental-loader": true,
	"--input-type": true, "--tsconfig": true, "--env-file": true, "-C": true, "--conditions": true}

// runCode classifies a runtime's arguments: --test runs tests; otherwise the
// code is inline (-e, -p), a script file (the first operand), or standard
// input (a here-document, or the whole command for a pipe).
func runCode(args []string, stdin, whole string, files Files) Run {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--test":
			return TestRun
		case a == "-e" || a == "--eval" || a == "-p" || a == "--print":
			if i+1 < len(args) {
				return checkIf(args[i+1])
			}
			return NoRun
		case strings.HasPrefix(a, "--eval=") || strings.HasPrefix(a, "--print="):
			return checkIf(a[strings.Index(a, "=")+1:])
		case valued[a]:
			i++
		case strings.HasPrefix(a, "-"):
		default:
			src, ok := files(workPath(a))
			switch {
			case !ok:
				return NoRun
			case ImportsFramework(src):
				return TestRun
			}
			return checkIf(src)
		}
	}
	if stdin != "" {
		return checkIf(stdin)
	}
	return checkIf(whole)
}

// workPath makes a path inside the work directory relative to it.
func workPath(p string) string {
	if strings.HasPrefix(p, env.WorkDir+"/") {
		return path.Clean(strings.TrimPrefix(p, env.WorkDir+"/"))
	}
	return path.Clean(p)
}

var (
	parseCall = regexp.MustCompile(`\bparse\b`)
	// builtinParse are parse functions of the platform, not the subject's.
	builtinParse = regexp.MustCompile(`\b(?:JSON|Date|path|URL|querystring)\.parse\b`)
)

func checkIf(code string) Run {
	if parseCall.MatchString(builtinParse.ReplaceAllString(code, "")) {
		return CheckRun
	}
	return NoRun
}

// unwrap drops leading variable assignments and the wrappers that run
// another command (env, time, timeout, npx and the like).
func unwrap(words []string) []string {
	for len(words) > 0 {
		w := path.Base(words[0])
		switch {
		case assignment.MatchString(words[0]):
			words = words[1:]
		case w == "env" || w == "time" || w == "nice" || w == "nohup" || w == "command" || w == "exec" || w == "--":
			words = words[1:]
		case w == "timeout":
			words = skipOptions(words[1:], map[string]bool{"-s": true, "--signal": true, "-k": true, "--kill-after": true})
			if len(words) > 0 {
				words = words[1:] // the duration
			}
		case w == "npx" || w == "bunx" || w == "pnpx":
			words = skipOptions(words[1:], map[string]bool{"-p": true, "--package": true})
		case (w == "npm" || w == "pnpm" || w == "yarn") && len(words) > 1 && (words[1] == "exec" || words[1] == "dlx"),
			w == "bun" && len(words) > 1 && words[1] == "x":
			words = skipOptions(words[2:], map[string]bool{"-p": true, "--package": true})
		default:
			return words
		}
	}
	return words
}

var assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

func skipOptions(words []string, withValue map[string]bool) []string {
	for len(words) > 0 && strings.HasPrefix(words[0], "-") {
		if withValue[words[0]] && len(words) > 1 {
			words = words[1:]
		}
		words = words[1:]
	}
	return words
}

// simpleCommand is one command of a shell line: its words with the quotes
// removed, and the text of its here-documents.
type simpleCommand struct {
	words []string
	stdin string
}

// splitShell splits a shell command into simple commands at unquoted
// control operators (;, &, &&, |, ||, parentheses, newlines). It keeps
// quoted text in one word, drops comments, and reads here-documents as the
// standard input of their command. It is not a full shell parser: it does
// not expand variables or follow command substitutions.
func splitShell(s string) []simpleCommand {
	var (
		out     []simpleCommand
		cur     simpleCommand
		word    strings.Builder
		inWord  bool
		pending []heredoc
	)
	endWord := func() {
		if inWord {
			cur.words = append(cur.words, word.String())
		}
		word.Reset()
		inWord = false
	}
	endCommand := func() {
		endWord()
		if len(cur.words) > 0 || cur.stdin != "" {
			out = append(out, cur)
		}
		cur = simpleCommand{}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\'':
			inWord = true
			j := strings.IndexByte(s[i+1:], '\'')
			if j < 0 {
				j = len(s) - i - 1
			}
			word.WriteString(s[i+1 : i+1+j])
			i += j + 1
		case c == '"':
			inWord = true
			for i++; i < len(s) && s[i] != '"'; i++ {
				if s[i] == '\\' && i+1 < len(s) && strings.IndexByte("\"\\$`", s[i+1]) >= 0 {
					i++
				}
				word.WriteByte(s[i])
			}
		case c == '\\' && i+1 < len(s):
			i++
			if s[i] != '\n' {
				inWord = true
				word.WriteByte(s[i])
			}
		case c == ' ' || c == '\t':
			endWord()
		case c == '#' && !inWord:
			for i+1 < len(s) && s[i+1] != '\n' {
				i++
			}
		case c == '\n':
			endCommand()
			for _, h := range pending {
				body, next := h.read(s, i+1)
				i = next - 1
				if h.owner < len(out) {
					out[h.owner].stdin += body
				}
			}
			pending = nil
		case c == '<' && strings.HasPrefix(s[i:], "<<") && !strings.HasPrefix(s[i:], "<<<"):
			delim, next := heredocDelimiter(s, i+2)
			endWord()
			// The command owning the here-document is the current one; it
			// is appended when it ends, at the latest at the newline.
			pending = append(pending, heredoc{delim: delim.text, strip: delim.strip, owner: len(out)})
			i = next - 1
		case c == '&' && (strings.HasSuffix(word.String(), ">") || strings.HasSuffix(word.String(), "<") || strings.HasPrefix(s[i:], "&>")):
			inWord = true
			word.WriteByte(c) // a redirection such as 2>&1 or &>
		case c == ';' || c == '&' || c == '|' || c == '(' || c == ')':
			endCommand()
		default:
			inWord = true
			word.WriteByte(c)
		}
	}
	endCommand()
	return out
}

type heredoc struct {
	delim string
	strip bool // <<- strips leading tabs
	owner int  // index in out of the command it feeds
}

type delimiter struct {
	text  string
	strip bool
}

// heredocDelimiter reads the delimiter after "<<" at i, with an optional
// "-" and quotes, and returns where the rest of the line continues.
func heredocDelimiter(s string, i int) (delimiter, int) {
	var d delimiter
	if i < len(s) && s[i] == '-' {
		d.strip = true
		i++
	}
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	var b strings.Builder
	for i < len(s) && strings.IndexByte(" \t\n;&|()<>", s[i]) < 0 {
		if s[i] != '\'' && s[i] != '"' && s[i] != '\\' {
			b.WriteByte(s[i])
		}
		i++
	}
	d.text = b.String()
	return d, i
}

// read returns the body of the here-document starting at i and the index
// after its closing line.
func (h heredoc) read(s string, i int) (string, int) {
	var body strings.Builder
	for i < len(s) {
		end := strings.IndexByte(s[i:], '\n')
		line := s[i:]
		next := len(s)
		if end >= 0 {
			line, next = s[i:i+end], i+end+1
		}
		if h.strip {
			line = strings.TrimLeft(line, "\t")
		}
		if line == h.delim {
			return body.String(), next
		}
		body.WriteString(line + "\n")
		i = next
	}
	return body.String(), i
}

// Step is one tool call for the granularity: whether its snapshot changed a
// code file (tests or body) and what it ran.
type Step struct {
	Edit bool
	Run  Run
	// Whole is set for a test run that runs every test (WholeTestRun).
	Whole bool
}

// Granularity is DR-106 metric 6 after Fucci et al. (2017): an episode is
// the edits up to and including a verification run (a test run or a check),
// counted when it has at least one edit. Median and SD (sample standard
// deviation) are of the edits per episode; nil when undefined.
type Granularity struct {
	TestRuns, CheckRuns, Episodes int
	// WholeTestRuns counts the test runs that run every test
	// (formal-plan.md 2.6).
	WholeTestRuns int
	// Unverified counts the edits after the last verification run.
	Unverified int
	Median, SD *float64
}

// Granulate measures the granularity of the tool calls of a trial, in order.
func Granulate(steps []Step) Granularity {
	var g Granularity
	var sizes []float64
	pending := 0
	for _, s := range steps {
		if s.Edit {
			pending++
		}
		switch s.Run {
		case TestRun:
			g.TestRuns++
			if s.Whole {
				g.WholeTestRuns++
			}
		case CheckRun:
			g.CheckRuns++
		default:
			continue
		}
		if pending > 0 {
			sizes = append(sizes, float64(pending))
		}
		pending = 0
	}
	g.Episodes, g.Unverified = len(sizes), pending
	if len(sizes) > 0 {
		m := median(sizes)
		g.Median = &m
	}
	if len(sizes) > 1 {
		sd := sampleSD(sizes)
		g.SD = &sd
	}
	return g
}

func median(x []float64) float64 {
	s := slices.Clone(x)
	slices.Sort(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

func sampleSD(x []float64) float64 {
	mean := 0.0
	for _, v := range x {
		mean += v
	}
	mean /= float64(len(x))
	ss := 0.0
	for _, v := range x {
		ss += (v - mean) * (v - mean)
	}
	return math.Sqrt(ss / float64(len(x)-1))
}

// StepsOf builds the steps of the tool calls of a transcript. A call is an
// edit when its snapshot is in edits. A Bash call that ran (not rejected
// before running) is classified with the files of its snapshot, then those
// of the snapshot before it (a script deleted by the same command), then
// the last Write of the path before the call (a script outside the work
// directory, which the snapshots do not hold). snapshot reads the files of a
// commit; "^" after a commit names the snapshot before it.
func StepsOf(calls []Call, commits map[string]string, edits map[string]bool, snapshot func(commit string) Files) []Step {
	steps := make([]Step, len(calls))
	written := map[string]string{}
	for i, c := range calls {
		commit, ok := commits[c.ID]
		steps[i].Edit = ok && edits[commit]
		if c.Name == "Bash" && !(c.IsError && strings.HasPrefix(c.Result, "<tool_use_error>")) {
			files := callFiles(commit, ok, snapshot, written)
			steps[i].Run = ClassifyCommand(c.Command, files)
			steps[i].Whole = steps[i].Run == TestRun && WholeTestRun(c.Command, files)
		}
		if c.Name == "Write" {
			written[workPath(c.FilePath)] = c.Content
		}
	}
	return steps
}

func callFiles(commit string, ok bool, snapshot func(string) Files, written map[string]string) Files {
	return func(p string) (string, bool) {
		if ok {
			for _, rev := range []string{commit, commit + "^"} {
				if s, found := snapshot(rev)(p); found {
					return s, true
				}
			}
		}
		s, found := written[p]
		return s, found
	}
}

// WholeTestRun tells whether a Bash command runs every test of the work
// directory (formal-plan.md 2.6, assumption G87): one of its simple commands
// is a test run (ClassifyCommand) that neither names a file of the work
// directory nor filters the tests by name. A package script defines the
// suite; only the words added after its name can narrow it. A test file run
// directly names a file. Words that are not readable files (directories,
// globs, name substrings) do not narrow, and redirections are not words of
// the command.
func WholeTestRun(command string, files Files) bool {
	for _, c := range splitShell(command) {
		c.words = dropRedirections(c.words)
		if classifySimple(c, command, files, 0) == TestRun && !narrowed(unwrap(c.words), files) {
			return true
		}
	}
	return false
}

// narrowed tells whether the words of a test run narrow the tests it runs.
func narrowed(words []string, files Files) bool {
	if len(words) == 0 {
		return false
	}
	prog, args := path.Base(words[0]), words[1:]
	switch {
	case prog == "npm" && len(args) > 0 && (args[0] == "test" || args[0] == "t" || args[0] == "tst"):
		return narrows(args[1:], files)
	case (prog == "npm" || prog == "bun") && len(args) > 0 && (args[0] == "run" || args[0] == "run-script"):
		return narrows(afterOperand(args[1:]), files)
	case prog == "pnpm" || prog == "yarn":
		if len(args) > 0 && (args[0] == "run" || args[0] == "run-script") {
			args = args[1:]
		}
		if _, ok := scripts(files)[firstOperand(args)]; ok {
			return narrows(afterOperand(args), files)
		}
		return narrowed(args, files)
	case (prog == "bun" || prog == "deno") && len(args) > 0 && args[0] == "test":
		return narrows(args[1:], files)
	}
	return narrows(args, files)
}

// afterOperand returns the words after the first operand (a script name).
func afterOperand(words []string) []string {
	for i, w := range words {
		if !strings.HasPrefix(w, "-") {
			return words[i+1:]
		}
	}
	return nil
}

// nameFilters are options of the test runners that select tests by name or
// run only some of them.
var nameFilters = map[string]bool{"-t": true, "--testNamePattern": true, "--test-name-pattern": true, "--test-skip-pattern": true,
	"-g": true, "--grep": true, "--fgrep": true, "--test-only": true, "--only": true, "--testPathPattern": true, "--filter": true,
	"--changed": true, "--related": true, "-o": true, "--onlyChanged": true}

// runnerValued are options of the runtimes and test runners that take the
// next word as their value.
var runnerValued = map[string]bool{"--reporter": true, "--config": true, "-c": true, "--root": true, "--dir": true, "--environment": true,
	"--pool": true, "--project": true, "--test-reporter": true, "--test-reporter-destination": true, "--timeout": true,
	"--testTimeout": true, "--test-timeout": true, "--outputFile": true}

// narrows tells whether arguments of a test run select some tests: a name
// filter, or an operand that is a file of the work directory.
func narrows(args []string, files Files) bool {
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, _, _ := strings.Cut(a, "=")
		switch {
		case nameFilters[name]:
			return true
		case (valued[a] || runnerValued[a]) && !strings.Contains(a, "="):
			i++
		case strings.HasPrefix(a, "-"):
		default:
			if _, ok := files(workPath(a)); ok {
				return true
			}
		}
	}
	return false
}

// redirection matches a redirection word: an optional descriptor or "&",
// then the operator, then possibly its target in the same word.
var redirection = regexp.MustCompile(`^(?:[0-9]*|&)(?:>>?|<)(?:&[0-9-]?)?`)

// dropRedirections takes the redirections and their targets out of the
// words of a simple command.
func dropRedirections(words []string) []string {
	var out []string
	for i := 0; i < len(words); i++ {
		w := words[i]
		m := redirection.FindString(w)
		switch {
		case m == "":
			out = append(out, w)
		case m == w && strings.ContainsAny(m[len(m)-1:], "<>") && i+1 < len(words):
			i++ // "> file": the target is the next word
		}
	}
	return out
}
