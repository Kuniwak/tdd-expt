package compliance_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/compliance"
)

func TestBodyFiles_shouldFollowRelativeImportsFromTheEntry(t *testing.T) {
	// setup: the entry imports a lexer (written with a .js extension, as
	// TypeScript ESM does) and re-exports a directory index; the lexer
	// requires a helper. A check script and a test import the body but are
	// not reached from it; a package import is not a file.
	files := map[string]string{
		"src/index.ts":      "import { lex } from './lexer.js';\nexport * from \"./ast\";\nimport x from 'typescript';\n",
		"src/lexer.ts":      "const h = require('../lib/helper');\n",
		"src/ast/index.ts":  "export type Node = {};\n",
		"lib/helper.cjs":    "module.exports = 1;\n",
		"check.mjs":         "import { parse } from './src/index.ts';\n",
		"src/index.test.ts": "import { parse } from './index.js';\n",
		"src/unused.ts":     "export {};\n",
	}
	read := func(p string) (string, bool) { s, ok := files[p]; return s, ok }

	// execute
	got := compliance.BodyFiles(read)

	// assert
	want := []string{"lib/helper.cjs", "src/ast/index.ts", "src/index.ts", "src/lexer.ts"}
	if keys := slices.Sorted(maps.Keys(got)); !slices.Equal(keys, want) {
		t.Errorf("want %v, got %v", want, keys)
	}
}

func TestBodyFiles_shouldBeEmptyWithoutTheEntry(t *testing.T) {
	// execute
	got := compliance.BodyFiles(func(string) (string, bool) { return "", false })

	// assert
	if len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestRefactor_shouldCountBodyEditsThatKeepTheBehaviorAndTheTests(t *testing.T) {
	// setup: stage 1 in turn 0, stage 2 in turns 1 and 2. Body edits at b,
	// c, d, f, g, h. The fixed set of each stage is evaluated by the fake.
	turns := []compliance.Turn{{Stage: 1}, {Stage: 2}, {Stage: 2}}
	ordered := []compliance.Snapshot{{Commit: "a", Turn: 0}, {Commit: "b", Turn: 0}, {Commit: "c", Turn: 1}, {Commit: "d", Turn: 1},
		{Commit: "e", Turn: 1}, {Commit: "f", Turn: 2}, {Commit: "g", Turn: 2}, {Commit: "h", Turn: 2}}
	eval := fake(map[string]compliance.Evaluation{
		"a": {Callable: true, Agreed: agreed("x")},
		"b": {Callable: true, Agreed: agreed("x")},      // same as a: preserving
		"c": {Callable: true, Agreed: agreed("x", "y")}, // changes behavior
		"d": {Callable: true, Agreed: agreed("x", "y")}, // same, but changes tests too
		"e": {Callable: false},                          // a test edit that breaks nothing of the body
		"f": {Callable: false},                          // uncallable body edit: left out
		"g": {Callable: true, Agreed: agreed("x", "y")}, // compared with d, skipping e and f: preserving
		"h": {Callable: true, Agreed: agreed("y")},      // drops x: changes behavior
	})
	body := map[string]bool{"b": true, "c": true, "d": true, "f": true, "g": true, "h": true}
	tests := map[string]bool{"d": true}

	// execute
	total, byStage, err := compliance.Refactor(turns, ordered, body, tests, eval)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if total != (compliance.Refactoring{BodyEdits: 6, Judged: 5, Preserving: 2}) {
		t.Errorf("total: got %+v", total)
	}
	want := []compliance.StageRefactoring{
		{Stage: 1, Refactoring: compliance.Refactoring{BodyEdits: 1, Judged: 1, Preserving: 1}},
		{Stage: 2, Refactoring: compliance.Refactoring{BodyEdits: 5, Judged: 4, Preserving: 1}},
	}
	if !slices.Equal(byStage, want) {
		t.Errorf("by stage: want %+v, got %+v", want, byStage)
	}
}

func TestRefactor_shouldLeaveOutABodyEditWithoutAnEarlierCallableSnapshot(t *testing.T) {
	// setup: the first body edit of the trial has nothing to compare with
	turns := []compliance.Turn{{Stage: 1}}
	ordered := []compliance.Snapshot{{Commit: "a", Turn: 0}, {Commit: "b", Turn: 0}}
	eval := fake(map[string]compliance.Evaluation{"a": {Callable: false}, "b": {Callable: true, Agreed: agreed()}})

	// execute
	total, _, err := compliance.Refactor(turns, ordered, map[string]bool{"b": true}, nil, eval)

	// assert
	if err != nil || total != (compliance.Refactoring{BodyEdits: 1}) {
		t.Errorf("got %+v (%v)", total, err)
	}
}

func TestRefactoringShare_shouldBeUndefinedWithoutJudgedEdits(t *testing.T) {
	// execute
	share, ok := compliance.Refactoring{BodyEdits: 4, Judged: 4, Preserving: 1}.Share()
	_, okNone := compliance.Refactoring{BodyEdits: 2}.Share()

	// assert
	if !ok || share != 0.25 || okNone {
		t.Errorf("got %v %v %v", share, ok, okNone)
	}
}
