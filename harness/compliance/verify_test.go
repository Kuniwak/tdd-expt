package compliance_test

import (
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
)

// chain is a package.json whose scripts a0 -> a -> b -> c run each other,
// c running last.
func chain(last string) compliance.Files {
	pj := `{"scripts":{"a0":"npm run a","a":"npm run b","b":"npm run c","c":"` + last + `"}}`
	return func(p string) (string, bool) { return pj, p == "package.json" }
}

func TestClassifyCommand(t *testing.T) {
	// setup: the files of the work directory at the time of the call
	files := map[string]string{
		"package.json":          `{"scripts":{"test":"vitest run","test:unit":"node --test","check":"node check.mjs","gen":"node scripts/gen.mjs","nothing":"echo no tests"}}`,
		"check.mjs":             "import { parse } from './src/index.ts';\nconsole.log(parse('a|b'));\n",
		"scripts/gen.mjs":       "console.log(JSON.parse('{}'));\n",
		"src/parser.test.ts":    "import { test } from 'node:test';\n",
		"tmp/probe.mjs":         "const m = await import('../src/index.ts'); m.parse('x');\n",
		"/tmp/outside.mjs":      "import { parse } from '/home/dev/work/src/index.ts'; parse('y');\n",
		"no-scripts/check.json": "{}",
	}
	read := func(p string) (string, bool) { s, ok := files[p]; return s, ok }
	noTestScript := func(p string) (string, bool) {
		if p == "package.json" {
			return `{"scripts":{}}`, true
		}
		return read(p)
	}
	testCases := map[string]struct {
		command string
		files   compliance.Files
		want    compliance.Run
	}{
		"npm test runs the test script":                      {"npm test", read, compliance.TestRun},
		"npm t":                                              {"npm t 2>&1 | tail -20", read, compliance.TestRun},
		"npm test without a test script":                     {"npm test", noTestScript, compliance.NoRun},
		"npm run of a script that runs node:test":            {"npm run test:unit", read, compliance.TestRun},
		"npm run of a check script":                          {"npm run -s check", read, compliance.CheckRun},
		"npm run of a script that does not parse":            {"npm run gen", read, compliance.NoRun},
		"npm run of a script that runs nothing":              {"npm run nothing", read, compliance.NoRun},
		"npx vitest after cd":                                {"cd /home/dev/work && npx vitest run src 2>&1 | tail -20", read, compliance.TestRun},
		"vitest from node_modules with env":                  {"CI=1 ./node_modules/.bin/vitest run", read, compliance.TestRun},
		"pnpm runs a binary":                                 {"pnpm vitest", read, compliance.TestRun},
		"yarn runs a script":                                 {"yarn test", read, compliance.TestRun},
		"bun test":                                           {"bun test", read, compliance.TestRun},
		"installing vitest is not a run":                     {"npm install -D vitest", read, compliance.NoRun},
		"node --test":                                        {"node --import tsx --test src/*.test.ts", read, compliance.TestRun},
		"running a test file directly":                       {"npx tsx src/parser.test.ts", read, compliance.TestRun},
		"type checking then testing":                         {"npx tsc --noEmit && npm test", read, compliance.TestRun},
		"a test run wins over a check":                       {"node check.mjs; npm test", read, compliance.TestRun},
		"inline code that calls parse":                       {`node -e "import('./src/index.ts').then(m => console.log(m.parse('a|b')))"`, read, compliance.CheckRun},
		"inline code with separators in quotes":              {`node -e 'const {parse}=require("./dist"); console.log(parse("a|b"))' && echo done`, read, compliance.CheckRun},
		"inline code without parse":                          {`node -e "console.log(JSON.parse('{}'))"`, read, compliance.NoRun},
		"a script file that calls parse":                     {"timeout 10 npx -y tsx check.mjs", read, compliance.CheckRun},
		"a script by its absolute path":                      {"node /home/dev/work/tmp/probe.mjs", read, compliance.CheckRun},
		"a script outside the work directory":                {"node /tmp/outside.mjs", read, compliance.CheckRun},
		"a script that does not parse":                       {"node scripts/gen.mjs", read, compliance.NoRun},
		"a missing script":                                   {"node missing.mjs", read, compliance.NoRun},
		"a heredoc that calls parse":                         {"node --input-type=module <<'EOF'\nimport { parse } from './src/index.ts';\nfor (const s of ['a', 'b; c']) console.log(parse(s));\nEOF\necho ok", read, compliance.CheckRun},
		"a heredoc that does not parse":                      {"cat > notes.txt <<EOF\nparse later; npm test\nEOF", read, compliance.NoRun},
		"code piped to node":                                 {`echo "console.log(require('./dist').parse('a'))" | node`, read, compliance.CheckRun},
		"node without code":                                  {"node --version", read, compliance.NoRun},
		"words in other commands are not runs":               {`grep -rn "npm test" . ; echo "node --test"`, read, compliance.NoRun},
		"a comment is not a run":                             {"ls # npm test", read, compliance.NoRun},
		"a line continuation":                                {"npx \\\n  vitest run", read, compliance.TestRun},
		"timeout with a signal":                              {"timeout -s KILL 30 npm test", read, compliance.TestRun},
		"npm alone":                                          {"npm", read, compliance.NoRun},
		"pnpm alone":                                         {"pnpm", read, compliance.NoRun},
		"an npm command that is not run":                     {"npm install check", read, compliance.NoRun},
		"a pnpm command that is not run":                     {"pnpm add test", read, compliance.NoRun},
		"node -e without code":                               {"node -e", read, compliance.NoRun},
		"env alone":                                          {"env", read, compliance.NoRun},
		"an assignment alone":                                {"CI=1", read, compliance.NoRun},
		"timeout alone":                                      {"timeout", read, compliance.NoRun},
		"timeout without a command":                          {"timeout 5", read, compliance.NoRun},
		"npx with options only":                              {"npx -y", read, compliance.NoRun},
		"npx with an option missing its value":               {"npx -p", read, compliance.NoRun},
		"quoted program and argument":                        {`'npm' "test"`, read, compliance.TestRun},
		"an empty quote ends where it closes":                {"node -e '' && npm test", read, compliance.TestRun},
		"an unterminated quote runs to the end":              {"node -e 'parse(1)", read, compliance.CheckRun},
		"a backslash in double quotes before a letter stays": {`"npm" "t\est"`, read, compliance.NoRun},
		"a trailing backslash in double quotes":              {`echo "abc\`, read, compliance.NoRun},
		"a trailing backslash":                               {`npm test \`, read, compliance.TestRun},
		"a comment at the start of a line":                   {"# npm test\necho", read, compliance.NoRun},
		"a heredoc without parse before a line with it":      {"node <<'EOF'\nconsole.log(1)\nEOF\necho parse", read, compliance.NoRun},
		"a heredoc with <<- and a quoted delimiter":          {"node <<-  \"END\"\n\tconsole.log(1)\n\tEND\necho parse", read, compliance.NoRun},
		"a test run after a heredoc":                         {"node <<'EOF'\nconsole.log(1)\nEOF\nnpm test", read, compliance.TestRun},
		"a test run after a <<- heredoc":                     {"node <<-  \"END\"\n\tconsole.log(1)\n\tEND\nnpm test", read, compliance.TestRun},
		"a test run after a heredoc at the end of a word":    {"node <<EOF;\nx\nEOF\nnpm test", read, compliance.TestRun},
		"a heredoc operator at the very end":                 {"cat <<", read, compliance.NoRun},
		"a heredoc dash at the very end":                     {"cat <<-", read, compliance.NoRun},
		"an escaped double quote stays in the word":          {`node -e "console.log(\"a\")" && npm test`, read, compliance.TestRun},
		"a heredoc delimiter ends at a space":                {"node <<EOF --input-type=module\nconsole.log(1)\nEOF\nnpm test", read, compliance.TestRun},
		"an empty line in a heredoc":                         {"node <<EOF\n\nx\nEOF\nnpm test", read, compliance.TestRun},
		"an unterminated heredoc":                            {"node <<EOF\nparse(1)\n", read, compliance.CheckRun},
		"a heredoc whose body calls parse":                   {"cat x | node <<EOF\nparse(1)\nEOF", read, compliance.CheckRun},
		"a script chain of three is followed":                {"npm run a", chain("vitest"), compliance.TestRun},
		"a script chain of four is not followed":             {"npm run a0", chain("vitest"), compliance.NoRun},
		"a script calling itself does not recurse":           {"npm run loop", func(p string) (string, bool) { return `{"scripts":{"loop":"npm run loop"}}`, p == "package.json" }, compliance.NoRun},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := compliance.ClassifyCommand(tc.command, tc.files)

			// assert
			if got != tc.want {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}

func TestGranulate_shouldMeasureTheEditsBetweenVerificationRuns(t *testing.T) {
	// setup: edit, edit, test; test again (no edit: not an episode); edit,
	// check (an edit in the same call counts before the run); edit, edit,
	// edit, test; one trailing edit never verified.
	e := compliance.Step{Edit: true}
	steps := []compliance.Step{e, e, {Run: compliance.TestRun}, {Run: compliance.TestRun}, e, {Edit: true, Run: compliance.CheckRun}, e, e, e, {Run: compliance.TestRun}, {}, e}

	// execute
	got := compliance.Granulate(steps)

	// assert: episodes of 2, 2, 3 edits
	if got.TestRuns != 3 || got.CheckRuns != 1 || got.Episodes != 3 || got.Unverified != 1 {
		t.Errorf("got %+v", got)
	}
	if got.Median == nil || *got.Median != 2 {
		t.Errorf("want median 2, got %v", got.Median)
	}
	if got.SD == nil || *got.SD < 0.5773 || *got.SD > 0.5774 {
		t.Errorf("want the sample SD 0.577, got %v", got.SD)
	}
}

func TestGranulate_shouldLeaveTheSpreadUndefinedBelowTwoEpisodes(t *testing.T) {
	// execute
	one := compliance.Granulate([]compliance.Step{{Edit: true}, {Edit: true}, {Run: compliance.TestRun}})
	none := compliance.Granulate([]compliance.Step{{Edit: true}})

	// assert
	if one.Median == nil || *one.Median != 2 || one.SD != nil {
		t.Errorf("got %+v", one)
	}
	if none.Median != nil || none.SD != nil || none.Unverified != 1 {
		t.Errorf("got %+v", none)
	}
}

func TestGranulate_shouldTakeTheMeanOfTheMiddleTwoForAnEvenCount(t *testing.T) {
	// setup: episodes of 1 and 4 edits
	e := compliance.Step{Edit: true}
	got := compliance.Granulate([]compliance.Step{e, {Run: compliance.TestRun}, e, e, e, e, {Run: compliance.CheckRun}})

	// assert
	if got.Median == nil || *got.Median != 2.5 {
		t.Errorf("want 2.5, got %v", got.Median)
	}
}

func TestStepsOf_shouldMarkEditsBySnapshotAndRunsByCommand(t *testing.T) {
	// setup: a Write of a test file, a Bash test run, a Bash run rejected
	// before running, a Read, and a check run whose script was written
	// outside the work directory by an earlier Write.
	calls := []compliance.Call{
		{ID: "t1", Name: "Write", FilePath: "/home/dev/work/a.test.ts"},
		{ID: "t2", Name: "Bash", Command: "npx vitest run", Result: "ok"},
		{ID: "t3", Name: "Bash", Command: "npx vitest run", Result: "<tool_use_error>bad</tool_use_error>", IsError: true},
		{ID: "t4", Name: "Read"},
		{ID: "t5", Name: "Write", FilePath: "/tmp/c.mjs", Content: "parse('a')"},
		{ID: "t6", Name: "Bash", Command: "node /tmp/c.mjs", Result: "a"},
	}
	commits := map[string]string{"t1": "c1", "t2": "c2", "t3": "c3", "t4": "c4", "t5": "c5", "t6": "c6"}
	edits := map[string]bool{"c1": true}
	none := func(string) (string, bool) { return "", false }

	// execute
	got := compliance.StepsOf(calls, commits, edits, func(string) compliance.Files { return none })

	// assert
	want := []compliance.Step{{Edit: true}, {Run: compliance.TestRun, Whole: true}, {}, {}, {}, {Run: compliance.CheckRun}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("step %d: want %+v, got %+v", i, want[i], got[i])
		}
	}
}

func TestStepsOf_shouldPreferTheSnapshotToAnEarlierWrite(t *testing.T) {
	// setup: the script was written without parse, then edited (not by
	// Write) to call parse; the snapshot of the run holds the new text.
	calls := []compliance.Call{
		{ID: "t1", Name: "Write", FilePath: "c.mjs", Content: "console.log(1)"},
		{ID: "t2", Name: "Bash", Command: "node c.mjs", Result: "a"},
	}
	snap := func(commit string) compliance.Files {
		return func(p string) (string, bool) { return "parse('a')", commit == "c2" && p == "c.mjs" }
	}

	// execute
	got := compliance.StepsOf(calls, map[string]string{"t1": "c1", "t2": "c2"}, nil, snap)

	// assert
	if got[1].Run != compliance.CheckRun {
		t.Errorf("got %+v", got)
	}
}

func TestWholeTestRun(t *testing.T) {
	// setup: the files of the work directory at the time of the call
	files := map[string]string{
		"package.json":       `{"scripts":{"test":"vitest run","test:unit":"node --test src/parser.test.ts","check":"node check.mjs"}}`,
		"check.mjs":          "import { parse } from './src/index.ts';\nconsole.log(parse('a|b'));\n",
		"src/parser.test.ts": "import { test } from 'node:test';\n",
	}
	read := func(p string) (string, bool) { s, ok := files[p]; return s, ok }
	testCases := map[string]struct {
		command string
		want    bool
	}{
		"npm test":                                       {"npm test", true},
		"npm test with redirections and a pipe":          {"npm t 2>&1 | tail -20", true},
		"npm test into a file":                           {"npm test > out.txt 2> err.txt", true},
		"npm test with a file after --":                  {"npm test -- src/parser.test.ts", false},
		"npm test with a name filter":                    {"npm test -- -t 'union'", false},
		"npm test with an option only":                   {"npm test -- --reporter verbose", true},
		"a package script fixes its own files":           {"npm run test:unit", true},
		"a package script with a file added":             {"npm run -s test:unit src/parser.test.ts", false},
		"yarn test with a filter":                        {"yarn test --grep union", false},
		"pnpm runs vitest on a file":                     {"pnpm vitest run src/parser.test.ts", false},
		"vitest run":                                     {"npx vitest run", true},
		"vitest run on a directory":                      {"npx vitest run src", true},
		"vitest run on a file":                           {"npx vitest run src/parser.test.ts", false},
		"vitest run on a file given as an absolute path": {"npx vitest run /home/dev/work/src/parser.test.ts", false},
		"vitest with a valued option":                    {"npx vitest run --reporter verbose", true},
		"vitest with a valued option before a file":      {"npx vitest --config vitest.config.ts src/parser.test.ts", false},
		"vitest with a name filter":                      {"npx vitest -t union", false},
		"vitest with a name filter given with =":         {"npx vitest --testNamePattern=union", false},
		"jest with a name filter":                        {"jest --testNamePattern union", false},
		"mocha with grep":                                {"mocha -g union", false},
		"node --test with a glob":                        {"node --import tsx --test src/*.test.ts", true},
		"node --test without operands":                   {"node --test", true},
		"node --test on a file":                          {"node --import tsx --test src/parser.test.ts", false},
		"node --test with a name pattern":                {"node --test --test-name-pattern=union", false},
		"node --test only":                               {"node --test --test-only", false},
		"bun test":                                       {"bun test", true},
		"bun test on a file":                             {"bun test src/parser.test.ts", false},
		"a test file run directly":                       {"npx tsx src/parser.test.ts", false},
		"a check is not a test run":                      {"node check.mjs", false},
		"no run":                                         {"ls", false},
		"type checking then testing":                     {"npx tsc --noEmit && npm test", true},
		"one whole run among others":                     {"npx vitest run src/parser.test.ts; npm test", true},
		"both outputs into a file":                       {"npm test &> src/parser.test.ts", true},
		"a redirection at the end":                       {"npm test >", true},
		"redirection operator with its file":             {"npm test > src/parser.test.ts", true},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// execute
			got := compliance.WholeTestRun(tc.command, read)

			// assert
			if got != tc.want {
				t.Errorf("want %v, got %v", tc.want, got)
			}
		})
	}
}

func TestGranulate_shouldCountTheWholeTestRuns(t *testing.T) {
	// setup: two whole test runs, one narrowed, one check
	steps := []compliance.Step{{Run: compliance.TestRun, Whole: true}, {Run: compliance.TestRun}, {Run: compliance.CheckRun}, {Run: compliance.TestRun, Whole: true}}

	// execute
	got := compliance.Granulate(steps)

	// assert
	if got.TestRuns != 3 || got.WholeTestRuns != 2 {
		t.Errorf("got %+v", got)
	}
}
