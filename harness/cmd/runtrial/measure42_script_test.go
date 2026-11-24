package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The tests of scripts/measure42.sh and scripts/measure42-records.py
// (docs/stage42-measurement-plan.md) run them on fake binaries and synthetic
// records; no trial runs.

func writeFile(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, string(b))
}

// summary is the summary.json of a trial that ended at stage 42.
func summary(outcome, sendBacks int, tok float64, secs int) map[string]any {
	return map[string]any{"summary": map[string]any{
		"Outcome": outcome, "Stage": 42,
		"PerStage":  map[string]any{"42": map[string]any{"Tok": tok, "Time": int64(secs) * int64(time.Second)}},
		"SendBacks": map[string]any{"42": sendBacks},
	}, "error": ""}
}

// scoring is the score.json of a sample scoring with the given numbers of
// wrong and right calls, sending the given counterexamples.
func scoring(wrong, right int, ces ...map[string]any) map[string]any {
	var records []map[string]any
	for i := 0; i < wrong; i++ {
		records = append(records, map[string]any{"Case": map[string]any{"Input": "a", "Mode": 1, "Want": 1}, "Result": map[string]any{"Outcome": 1}})
	}
	for i := 0; i < right; i++ {
		records = append(records, map[string]any{"Case": map[string]any{"Input": "b", "Mode": 0, "Want": 2}, "Result": map[string]any{"Outcome": 1}})
	}
	// A call of no requirement is never wrong.
	records = append(records, map[string]any{"Case": map[string]any{"Input": "c", "Mode": 0, "Want": 0}, "Result": map[string]any{"Outcome": 0}})
	return map[string]any{"report": map[string]any{}, "result": result(ces...), "records": records}
}

func recheck(ces ...map[string]any) map[string]any {
	return map[string]any{"recheck": true, "result": result(ces...)}
}

func result(ces ...map[string]any) map[string]any {
	if len(ces) == 0 {
		return map[string]any{"Counterexample": nil}
	}
	r := map[string]any{"Counterexample": ces[0]}
	if len(ces) > 1 {
		r["More"] = ces[1:]
	}
	return r
}

func ce(outcome int) map[string]any {
	return map[string]any{"Outcome": outcome, "Input": "x", "Mode": 1, "Error": ""}
}

func records(t *testing.T, dir string) {
	t.Helper()
	// S1: passed at its 3rd scoring after 2 send-backs; 25 wrong inputs at
	// its 1st scoring (sent 20), a recheck, then 5 wrong, then none.
	s1 := filepath.Join(dir, "S1", "attempt2")
	writeJSON(t, filepath.Join(s1, "summary.json"), summary(0, 2, 10.5, 600))
	twenty := make([]map[string]any, 20)
	for i := range twenty {
		twenty[i] = ce(0)
	}
	writeJSON(t, filepath.Join(s1, "scoring", "42-000", "score.json"), scoring(25, 5, twenty...))
	writeJSON(t, filepath.Join(s1, "scoring", "42-001", "score.json"), recheck(ce(0)))
	writeJSON(t, filepath.Join(s1, "scoring", "42-002", "score.json"), scoring(5, 25, ce(0), ce(1), ce(2)))
	writeJSON(t, filepath.Join(s1, "scoring", "42-003", "score.json"), scoring(0, 30))
	// S2: truncated at stage 42 after 12 send-backs; 21 wrong inputs at its
	// 12th scoring, in the later half.
	s2 := filepath.Join(dir, "S2", "attempt1")
	writeJSON(t, filepath.Join(s2, "summary.json"), summary(1, 12, 20.25, 900))
	for n := 0; n < 12; n++ {
		wrong := 2
		if n == 11 {
			wrong = 21
		}
		writeJSON(t, filepath.Join(s2, "scoring", fmt.Sprintf("42-%03d", n), "score.json"), scoring(wrong, 1, ce(1)))
	}
	writeJSON(t, filepath.Join(s2, "scoring", "42-012", "score.json"), recheck(ce(3)))
	writeFile(t, filepath.Join(dir, "done.txt"), "S1 attempt2\nS2 attempt1\n")
	// A redone attempt is not reported.
	writeJSON(t, filepath.Join(dir, "S1", "attempt1", "summary.json"), summary(1, 99, 1000, 1000))
}

func runRecords(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command("python3", append([]string{"-I", "../../scripts/measure42-records.py"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("measure42-records.py %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func TestMeasure42Report_shouldReportOnlyPooledAndOrderedValues(t *testing.T) {
	// setup
	skipUnlessScripts(t)
	dir := t.TempDir()
	records(t, dir)

	// execute
	got := runRecords(t, "report", dir)

	// assert: the form of docs/stage42-measurement-plan.md 6, fixed before
	// the real records.
	want := `trials accepted: 2 (missing: 0)
passed stage 42: 1
truncated at stage 42: 1
stopped by the usage stop: no
send-backs at stage 42: sum 14, in order 2 12
token cost at stage 42 (USD, both trials): 30.75
time cost at stage 42 (seconds, both trials): 1500
sample scorings: 15; rechecks: 2
counterexamples sent: 37 (timeouts 1, uncallable 1)
sample scorings with more than 20 wrong inputs: 2; trials with one in the later half: 1
wrong inputs per sample scoring, both trials, by scoring number:
  1-10: mean 3.8 max 25 (13 scorings)
  11-20: mean 11.5 max 21 (2 scorings)
`
	if !strings.HasPrefix(got, want) {
		t.Errorf("want\n%s\ngot\n%s", want, got)
	}
	for _, name := range []string{"S1", "S2", "attempt"} {
		if strings.Contains(got, name) {
			t.Errorf("the report must not name a trial (%s):\n%s", name, got)
		}
	}
}

func rateLimit(util float64, resets int64) string {
	return fmt.Sprintf(`{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","unifiedWindows":{"seven_day":{"utilization":%g,"resetsAt":%d}}}}`, util, resets)
}

func TestMeasure42Usage_shouldSumTheRiseOfTheSevenDayWindowOverEveryAttempt(t *testing.T) {
	// setup: S1 (a redone attempt and the accepted one) and S2 in one
	// window from 0.10 to 0.70, then, after a reset, a new window from 0.00
	// to 0.25; other lines are skipped.
	skipUnlessScripts(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "S1", "attempt1", "transcript.jsonl"), rateLimit(0.10, 100)+"\n"+`{"type":"assistant"}`+"\nnot json\n"+rateLimit(0.30, 100)+"\n")
	writeFile(t, filepath.Join(dir, "S1", "attempt2", "transcript.jsonl"), rateLimit(0.50, 100)+"\n"+rateLimit(0.05, 200)+"\n")
	writeFile(t, filepath.Join(dir, "S2", "attempt1", "transcript.jsonl"), rateLimit(0.70, 100)+"\n"+rateLimit(0.00, 200)+"\n"+rateLimit(0.25, 200)+"\n")

	// execute
	got := strings.TrimSpace(runRecords(t, "usage", dir))

	// assert
	if got != "0.850" {
		t.Errorf("want 0.850, got %s", got)
	}
}

func TestMeasure42Usage_shouldSayUnknownWithoutAnEvent(t *testing.T) {
	// setup
	skipUnlessScripts(t)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "S1", "attempt1", "transcript.jsonl"), `{"type":"assistant"}`+"\n")

	// execute
	got := strings.TrimSpace(runRecords(t, "usage", dir))

	// assert
	if got != "unknown" {
		t.Errorf("want unknown, got %s", got)
	}
}

// fakeMeasureBin writes stand-ins for runtrial, classify, health and pregen.
// The fake runtrial logs its arguments and writes the records of a trial
// that passed; with FAKE_USAGE set, it writes a rate-limit event of that
// utilization and waits for its stop file before it ends.
func fakeMeasureBin(t *testing.T) (bin, path string) {
	t.Helper()
	bin, path = fakeBin(t)
	scripts := map[string]string{
		filepath.Join(bin, "runtrial"): `#!/bin/sh
echo "runtrial $*" >> "$FAKE_LOG"
rec= stop=
while [ $# -gt 0 ]; do
  case "$1" in -record) rec=$2 ;; -stop-file) stop=$2 ;; esac
  shift
done
mkdir -p "$rec/scoring/42-000"
[ -n "${FAKE_CONTAINERS:-}" ] && echo '{"agent":"tx-a"}' > "$rec/containers.json"
echo '{"recheck":true,"result":{"Counterexample":null}}' > "$rec/scoring/42-000/score.json"
if [ -n "${FAKE_USAGE:-}" ]; then
  printf '{"type":"rate_limit_event","rate_limit_info":{"unifiedWindows":{"seven_day":{"utilization":0,"resetsAt":1}}}}\n{"type":"rate_limit_event","rate_limit_info":{"unifiedWindows":{"seven_day":{"utilization":%s,"resetsAt":1}}}}\n' "$FAKE_USAGE" > "$rec/transcript.jsonl"
  i=0
  while [ ! -e "$stop" ] && [ $i -lt 100 ]; do sleep 0.1; i=$((i + 1)); done
  echo '{"summary":{"Outcome":1,"Stage":42,"PerStage":{"42":{"Tok":1,"Time":1000000000}},"SendBacks":{"42":1}},"error":""}' > "$rec/summary.json"
  exit 0
fi
echo '{"summary":{"Outcome":0,"Stage":42,"PerStage":{"42":{"Tok":1,"Time":1000000000}},"SendBacks":{"42":0}},"error":""}' > "$rec/summary.json"
`,
		filepath.Join(bin, "pregen"): "#!/bin/sh\necho \"pregen $*\" >> \"$FAKE_LOG\"\n",
	}
	for p, s := range scripts {
		if err := os.WriteFile(p, []byte(s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return bin, path
}

// calibration writes an attempt of the calibration pair with two trials
// whose last scoring at stage 41 has a usable subject.
func calibration(t *testing.T) string {
	t.Helper()
	attempt := filepath.Join(t.TempDir(), "attempt1")
	for _, trial := range []string{"P", "Q"} {
		writeFile(t, filepath.Join(attempt, trial, "scoring", "41-003", "subject", "src", "index.ts"), "export function parse() {}\n")
		writeFile(t, filepath.Join(attempt, trial, "scoring", "41-003", "subject", "package.json"), "{}\n")
	}
	return attempt
}

func runMeasure42(t *testing.T, calib, runs, bin, path string, env ...string) string {
	t.Helper()
	cmd := exec.Command("bash", "../../scripts/measure42.sh", calib, runs, "/dev/null")
	cmd.Env = append(append(os.Environ(), "MEASURE42_BIN="+bin, "PATH="+path, "FAKE_LOG="+filepath.Join(runs, "..", "calls.log"),
		"MEASURE42_SAMPLES="+filepath.Join(runs, "..", "samples-m42")), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("measure42.sh: %v\n%s", err, out)
	}
	return string(out)
}

func TestMeasure42Script_shouldDrawTheSamplesAndRunBothStartsAtStage42(t *testing.T) {
	// setup
	skipUnlessScripts(t)
	bin, path := fakeMeasureBin(t)
	runs := filepath.Join(t.TempDir(), "measure42")
	calib := calibration(t)

	// exercise
	out := runMeasure42(t, calib, runs, bin, path)

	// verify: the starts, drawn at random to S1 and S2; the samples of
	// stage 42 alone, drawn in advance; two trials of stage 42 alone in the
	// C condition with type c, pair 4001 and the limits scaled by 3; and the
	// pooled report.
	for _, s := range []string{"S1", "S2"} {
		if _, err := os.Stat(filepath.Join(runs, "starts", s, "src", "index.ts")); err != nil {
			t.Error(err)
		}
	}
	calls := lines(t, filepath.Join(runs, "..", "calls.log"))
	var pregen, trials []string
	for _, c := range calls {
		switch {
		case strings.HasPrefix(c, "pregen "):
			pregen = append(pregen, c)
		case strings.HasPrefix(c, "runtrial "):
			trials = append(trials, c)
		}
	}
	samples := filepath.Join(runs, "..", "samples-m42")
	if len(pregen) != 1 {
		t.Fatalf("want pregen once, got %v", pregen)
	}
	for _, want := range []string{"-dir " + samples, "-first-pair 4001", "-last-pair 4001", "-first-stage 42", "-last-stage 42", "-scorings 301"} {
		if !strings.Contains(pregen[0], want) {
			t.Errorf("want %q in %q", want, pregen[0])
		}
	}
	if len(trials) != 2 {
		t.Fatalf("want 2 trials, got %v", trials)
	}
	for _, s := range []string{"S1", "S2"} {
		n := 0
		for _, c := range trials {
			if strings.Contains(c, "-start-dir "+filepath.Join(runs, "starts", s)+" ") && strings.Contains(c, "-record "+filepath.Join(runs, s, "attempt1")+" ") {
				n++
			}
		}
		if n != 1 {
			t.Errorf("want one trial from %s, got %v", s, trials)
		}
	}
	for _, c := range trials {
		if strings.Contains(c, "-group") {
			t.Errorf("want no group on the command line (DR-109; the pilot b runs as C), got %q", c)
		}
		for _, want := range []string{"-type c", "-pair 4001", "-phase pilot-b", "-first-stage 42", "-last-stage 42", "-limit-scale 3",
			"-stop-file " + filepath.Join(runs, "stop"), "-token-file /dev/null", "-samples " + samples} {
			if !strings.Contains(c, want) {
				t.Errorf("want %q in %q", want, c)
			}
		}
	}
	if done := strings.Join(lines(t, filepath.Join(runs, "done.txt")), ","); done != "S1 attempt1,S2 attempt1" && done != "S2 attempt1,S1 attempt1" {
		t.Errorf("want both trials done at attempt 1, got %s", done)
	}
	if !strings.Contains(out, "passed stage 42: 2") {
		t.Errorf("want the pooled report at the end, got:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(runs, "report.txt")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(runs, "hostmon", "mem.tsv")); err != nil {
		t.Errorf("want the host monitor run: %v", err)
	}
}

func TestMeasure42Script_shouldRedoATrialWithAHarnessFaultAndSkipDoneTrialsOnARestart(t *testing.T) {
	// setup: the first attempt of S1 has a harness-side fault.
	skipUnlessScripts(t)
	bin, path := fakeMeasureBin(t)
	runs := filepath.Join(t.TempDir(), "measure42")
	calib := calibration(t)
	faults := filepath.Join(t.TempDir(), "faults")
	writeFile(t, faults, filepath.Join(runs, "S1", "attempt1")+"\n")

	// exercise: run, then start again.
	runMeasure42(t, calib, runs, bin, path, "FAKE_FAULTS="+faults)
	runMeasure42(t, calib, runs, bin, path, "FAKE_FAULTS="+faults)

	// verify: 3 trials in all, S1 accepted at attempt 2; the restart keeps
	// the starts and runs no trial again.
	n := 0
	for _, c := range lines(t, filepath.Join(runs, "..", "calls.log")) {
		if strings.HasPrefix(c, "runtrial ") {
			n++
		}
	}
	if n != 3 {
		t.Errorf("want 3 trials, got %d", n)
	}
	done := strings.Join(lines(t, filepath.Join(runs, "done.txt")), ",")
	if !strings.Contains(done, "S1 attempt2") || strings.Count(done, "attempt") != 2 {
		t.Errorf("want S1 accepted at attempt 2 and 2 trials done, got %s", done)
	}
}

func TestMeasure42Script_shouldStopBothTrialsOnceTheyUsedTheSevenDayWindow(t *testing.T) {
	// setup: each fake trial reports the seven-day window of the account
	// rising from 0 to 1.0 and runs until its stop file exists.
	skipUnlessScripts(t)
	bin, path := fakeMeasureBin(t)
	runs := filepath.Join(t.TempDir(), "measure42")
	calib := calibration(t)

	// exercise
	out := runMeasure42(t, calib, runs, bin, path, "FAKE_USAGE=1", "MEASURE42_POLL=1")

	// verify: the stop file stopped both, and neither was redone.
	if _, err := os.Stat(filepath.Join(runs, "stop")); err != nil {
		t.Fatalf("want the stop file: %v", err)
	}
	if !strings.Contains(out, "stopped by the usage stop: yes") || !strings.Contains(out, "truncated at stage 42: 2") {
		t.Errorf("want both trials stopped, got:\n%s", out)
	}
	log := strings.Join(lines(t, filepath.Join(runs, "measure42.log")), "\n")
	if !strings.Contains(log, "seven-day window used 1.000") {
		t.Errorf("want the stop logged with the pooled use, got:\n%s", log)
	}
}

// runStarts runs scripts/measure42-starts.py with args and returns its
// output.
func runStarts(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("python3", append([]string{"-I", "../../scripts/measure42-starts.py"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("measure42-starts.py %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func TestMeasure42Starts_shouldCopyTheLastScoringOfAGivenStage(t *testing.T) {
	// setup: two trials with scorings at stages 31 and 41; the last scoring
	// of stage 31 is 31-002 (the start of a cut plan's run at stage 32,
	// freeze-procedure.md 1)
	skipUnlessScripts(t)
	attempt := calibration(t)
	for _, trial := range []string{"P", "Q"} {
		for _, n := range []string{"001", "002"} {
			writeFile(t, filepath.Join(attempt, trial, "scoring", "31-"+n, "subject", "src", "index.ts"), "// 31-"+n+"\n")
		}
	}
	out := filepath.Join(t.TempDir(), "starts")

	// execute
	runStarts(t, "make", attempt, out, "31")

	// assert
	for _, s := range []string{"S1", "S2"} {
		b, err := os.ReadFile(filepath.Join(out, s, "src", "index.ts"))
		if err != nil || string(b) != "// 31-002\n" {
			t.Errorf("%s: want the subject of 31-002, got %q, %v", s, b, err)
		}
	}
	if got := strings.TrimSpace(runStarts(t, "check", attempt, "31")); got != "both trials have a usable start" {
		t.Errorf("want both usable at stage 31, got %q", got)
	}
}

func TestMeasure42Starts_shouldCopyTheLastScoringOfStage41ByDefault(t *testing.T) {
	skipUnlessScripts(t)
	attempt := calibration(t)
	writeFile(t, filepath.Join(attempt, "P", "scoring", "31-001", "subject", "src", "index.ts"), "// 31\n")
	out := filepath.Join(t.TempDir(), "starts")

	runStarts(t, "make", attempt, out)

	for _, s := range []string{"S1", "S2"} {
		if b, err := os.ReadFile(filepath.Join(out, s, "src", "index.ts")); err != nil || string(b) != "export function parse() {}\n" {
			t.Errorf("%s: want the subject of 41-003, got %q, %v", s, b, err)
		}
	}
}

func TestMeasure42Script_shouldRecordATrialStoppedInItsFourthAttemptAsMissing(t *testing.T) {
	// setup: S1 stopped in its fourth attempt
	skipUnlessScripts(t)
	bin, path := fakeMeasureBin(t)
	runs := filepath.Join(t.TempDir(), "measure42")
	calib := calibration(t)
	for _, a := range []string{"attempt1", "attempt2", "attempt3", "attempt4"} {
		if err := os.MkdirAll(filepath.Join(runs, "S1", a), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// exercise
	runMeasure42(t, calib, runs, bin, path)

	// verify: only S2 runs; S1 is missing without a fifth attempt
	n := 0
	for _, c := range lines(t, filepath.Join(runs, "..", "calls.log")) {
		if strings.HasPrefix(c, "runtrial ") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("want 1 trial, got %d", n)
	}
	if _, err := os.Stat(filepath.Join(runs, "S1", "attempt5")); err == nil {
		t.Error("want no fifth attempt")
	}
	if missing := lines(t, filepath.Join(runs, "missing.txt")); len(missing) != 1 || missing[0] != "S1" {
		t.Errorf("want S1 missing, got %q", missing)
	}
}

func TestMeasure42Script_shouldUseTheTestsDockerOnThePathWithPairsKeepPath(t *testing.T) {
	// setup: Docker's directory under HOME has a docker of its own
	skipUnlessScripts(t)
	bin, path := fakeMeasureBin(t)
	path, calls := loggingDocker(t, path)
	home, homeCalls := homeDocker(t)

	// exercise
	runMeasure42(t, calibration(t), filepath.Join(t.TempDir(), "measure42"), bin, path, "HOME="+home, "PAIRS_KEEP_PATH=1", "FAKE_CONTAINERS=1")

	// verify: the docker on the PATH removed the containers of both trials
	rm := 0
	for _, c := range lines(t, calls) {
		if c == "rm" {
			rm++
		}
	}
	if rm != 2 {
		t.Errorf("want the stand-in to remove the containers of 2 trials, got %d", rm)
	}
	if b, err := os.ReadFile(homeCalls); err == nil {
		t.Errorf("want Docker's docker unused, got calls %q", b)
	}
}
