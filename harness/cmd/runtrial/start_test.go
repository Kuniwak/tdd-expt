package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/cost"
	"github.com/Kuniwak/tdd-expt/harness/env"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// startDir makes a start of the work directory holding src/index.ts.
func startDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "R")
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "index.ts"), []byte("export function parse() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// pilotB returns the options of a trial of the pilot b from stage 11 to 20.
func pilotB(t *testing.T, start string) options {
	t.Helper()
	dir := t.TempDir()
	token := filepath.Join(dir, "token")
	_ = os.WriteFile(token, []byte("x"), 0o644)
	return options{group: "C", typ: "a", pair: 3001, phase: "pilot-b", record: filepath.Join(dir, "record"), tokenFile: token, harness: ".",
		startDir: start, firstStage: 11, lastStage: 20}
}

func TestNewRun_shouldStartAPilotBTrialAtTheGivenStage(t *testing.T) {
	// setup
	o := pilotB(t, startDir(t))

	// execute
	r, err := newRun(o)

	// assert
	if err != nil {
		t.Fatal(err)
	}
	if r.start == nil || r.start.dir != o.startDir || r.start.first != 11 || r.lastStage != 20 {
		t.Errorf("want stages 11 to 20 from %s, got start %+v and last stage %d", o.startDir, r.start, r.lastStage)
	}
}

func TestNewRun_shouldRefuseAPilotBTrialWithoutAUsableStart(t *testing.T) {
	withGit := startDir(t)
	if err := os.MkdirAll(filepath.Join(withGit, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(startDir(t), "src", "index.ts")
	testCases := map[string]func(o *options){
		"T group (CLAUDE.md)":          func(o *options) { o.group = "T" },
		"no start directory":           func(o *options) { o.startDir = "" },
		"missing start directory":      func(o *options) { o.startDir = filepath.Join(t.TempDir(), "none") },
		"start that is a file":         func(o *options) { o.startDir = file },
		"start with its own .git":      func(o *options) { o.startDir = withGit },
		"stage 1 (a new project)":      func(o *options) { o.firstStage = 1 },
		"last stage before the first":  func(o *options) { o.lastStage = 10 },
		"last stage after stage 43":    func(o *options) { o.lastStage = 44 },
		"first stage after stage 43":   func(o *options) { o.firstStage, o.lastStage = 44, 44 },
		"no first stage (flag absent)": func(o *options) { o.firstStage = 0 },
	}
	for name, change := range testCases {
		t.Run(name, func(t *testing.T) {
			// setup
			o := pilotB(t, startDir(t))
			change(&o)

			// execute
			_, err := newRun(o)

			// assert: refused before the record directory is made
			if err == nil {
				t.Error("want an error")
			}
			if _, serr := os.Stat(o.record); serr == nil {
				t.Error("want no record directory")
			}
		})
	}
}

func TestNewRun_shouldRefuseAStartOutsideThePilotB(t *testing.T) {
	testCases := map[string]func(o *options){
		"start directory": func(o *options) { o.startDir = startDir(t) },
		"first stage":     func(o *options) { o.firstStage = 2 },
		"last stage":      func(o *options) { o.lastStage = 5 },
	}
	for name, change := range testCases {
		t.Run(name, func(t *testing.T) {
			// setup: a pilot trial, which always starts at stage 1 in an empty
			// work directory.
			o := pilotB(t, "")
			o.firstStage, o.lastStage, o.phase = 0, 0, "pilot"
			change(&o)

			// execute
			_, err := newRun(o)

			// assert
			if err == nil {
				t.Error("want an error")
			}
		})
	}
}

func TestOpening_shouldSendTheRequestOfStageOneOutsideThePilotB(t *testing.T) {
	// setup
	r := &run{phase: "pilot", typ: stage.TypeC}

	// execute
	k, msg := r.opening()

	// assert
	if k != 1 || msg != stage.Request(stage.TypeC, 1) {
		t.Errorf("want stage 1 and its request, got %d %q", k, msg)
	}
}

func TestOpening_shouldTakeOverTheProjectInThePilotB(t *testing.T) {
	// setup
	r := &run{phase: "pilot-b", typ: stage.TypeB, start: &start{dir: "R", first: 11}}

	// execute
	k, msg := r.opening()

	// assert
	if k != 11 || msg != stage.Continuation(stage.TypeB, 11) {
		t.Errorf("want stage 11 and the continuation, got %d %q", k, msg)
	}
}

func TestScope_shouldScoreTheLastStageOfThePilotBAsAMilestone(t *testing.T) {
	// setup
	r := &run{phase: "pilot-b", lastStage: 20, start: &start{first: 11}}

	// assert: the last stage is a temporary milestone, as stage 5 of the
	// pilot; the other stages keep their scope.
	if r.scope(20) != protocol.Milestone || r.scope(12) != protocol.PerTurn || r.scope(19) != protocol.Milestone {
		t.Errorf("want stage 20 and 19 milestones and stage 12 per turn, got %v %v %v", r.scope(20), r.scope(12), r.scope(19))
	}
}

func TestLimits_shouldStopAPilotBTrialAsAPilotTrial(t *testing.T) {
	// setup
	r := &run{phase: "pilot-b"}

	// assert
	if !r.truncated(12, cost.Cost{}, 8*time.Hour, 0) || !r.truncated(12, cost.Cost{}, time.Hour, 100) || r.truncated(12, cost.Cost{}, 7*time.Hour, 99) {
		t.Errorf("a pilot b trial stops at 8 hours or 100 send-backs")
	}
}

func TestSeed_shouldPutTheStartInTheWorkDirectoryAsOneCommit(t *testing.T) {
	// setup
	dir := startDir(t)
	r := &run{record: t.TempDir(), lastStage: 20, start: &start{dir: dir, first: 11}}
	var copied []string
	copyIn := func(container, src, dst string) error {
		copied = append(copied, container, src, dst)
		return nil
	}
	var docker [][]string
	d := func(args ...string) (string, error) {
		docker = append(docker, args)
		return "", nil
	}

	// execute
	err := r.seed(d, copyIn, "agent")

	// assert: copied into the work directory, then committed there in the
	// agent's container (as the agent's user, whose git identity the image
	// sets).
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(copied, " ") != "agent "+dir+" "+env.WorkDir {
		t.Errorf("want %s copied into %s, got %v", dir, env.WorkDir, copied)
	}
	if len(docker) != 1 || docker[0][0] != "exec" || docker[0][1] != "agent" ||
		!strings.Contains(strings.Join(docker[0], " "), "git -C "+env.WorkDir+" add -A") ||
		!strings.Contains(strings.Join(docker[0], " "), "git -C "+env.WorkDir+" commit -q -m") {
		t.Errorf("want one commit of the start in the work directory, got %v", docker)
	}
}

func TestSeed_shouldRecordTheStart(t *testing.T) {
	// setup
	dir := startDir(t)
	r := &run{record: t.TempDir(), lastStage: 20, start: &start{dir: dir, first: 11}, limitScale: 3}

	// execute
	err := r.seed(func(...string) (string, error) { return "", nil }, func(string, string, string) error { return nil }, "agent")

	// assert
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(r.record, "start.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Dir        string            `json:"dir"`
		FirstStage int               `json:"first_stage"`
		LastStage  int               `json:"last_stage"`
		Files      map[string]string `json:"files"`
		LimitScale int               `json:"limit_scale"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("export function parse() {}\n"))
	if got.Dir != dir || got.FirstStage != 11 || got.LastStage != 20 || len(got.Files) != 1 || got.Files["src/index.ts"] != hex.EncodeToString(sum[:]) || got.LimitScale != 3 {
		t.Errorf("want the start, its stages, the sha256 of src/index.ts and the limit scale, got %+v", got)
	}
}

func TestSeed_shouldFailWhenTheCopyFails(t *testing.T) {
	// setup
	r := &run{record: t.TempDir(), lastStage: 20, start: &start{dir: startDir(t), first: 11}}
	committed := false

	// execute
	err := r.seed(func(...string) (string, error) { committed = true; return "", nil },
		func(string, string, string) error { return os.ErrPermission }, "agent")

	// assert
	if err == nil || committed {
		t.Errorf("want an error before the commit, got %v (committed %v)", err, committed)
	}
}
