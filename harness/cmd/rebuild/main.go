// Command rebuild rebuilds the tests the fixed agent of cmd/testability
// wrote at a stage, from its transcript under testability/<stage>/ of a
// record, for the records measured before the tests were kept
// (assumptions-goal2.md G157, DR-136). The stage's code is prepared as the
// measurement prepared it, and the agent's changes are replayed on it in a
// fresh agent container (package rebuild).
//
// Usage: rebuild [-check] [-stages 19,28,...] <record dir>...
// Without -check, a stage is rebuilt into testability/<stage>/written only
// when no tests were kept there, and testability/<stage>/rebuilt.txt marks
// it. With -check, every stage with a transcript is rebuilt into
// testability/<stage>/rebuilt, to be compared with the tests kept (the
// check of G157 on pilot c). A record that fails keeps its error in
// rebuild-error.txt. Only counts are printed, never a record's path
// (blinding, G42).
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/blind"
	"github.com/Kuniwak/tdd-expt/harness/env"
	"github.com/Kuniwak/tdd-expt/harness/metrics"
	"github.com/Kuniwak/tdd-expt/harness/rebuild"
	"github.com/Kuniwak/tdd-expt/harness/testability"
)

const errorFile = "rebuild-error.txt"

func main() {
	harness := flag.String("harness", ".", "harness module directory")
	check := flag.Bool("check", false, "rebuild every stage with a transcript into testability/<stage>/rebuilt, beside the tests kept")
	stagesFlag := flag.String("stages", "", "comma-separated stages (default: every stage with a transcript)")
	flag.Parse()
	var only []int
	for _, s := range strings.Split(*stagesFlag, ",") {
		if k, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
			only = append(only, k)
		}
	}
	allow := readDomains(filepath.Join(*harness, "env", "allow-domains.txt"))
	proxy := readDomains(filepath.Join(*harness, "env", "proxy-domains.txt"))
	failed, built := 0, 0
	for _, rec := range flag.Args() {
		n, err := once(rec, func(rec string) (int, error) { return record(*harness, rec, only, *check, allow, proxy) })
		built += n
		if err != nil {
			failed++
			fmt.Fprintln(os.Stderr, err)
		}
	}
	fmt.Fprintf(os.Stderr, "rebuild: %d stages rebuilt; %d of %d records failed\n", built, failed, len(flag.Args()))
}

func once(rec string, f func(string) (int, error)) (int, error) {
	if b, err := os.ReadFile(filepath.Join(rec, errorFile)); err == nil {
		return 0, fmt.Errorf("failed before: %s", strings.TrimSpace(string(b)))
	}
	n, err := f(rec)
	if err == nil {
		return n, nil
	}
	kept := os.WriteFile(filepath.Join(rec, errorFile), []byte(blind.Error(rec, err).Error()+"\n"), 0o644)
	return n, blind.Error(rec, errors.Join(err, kept))
}

func record(harness, rec string, only []int, check bool, allow, proxy []string) (int, error) {
	stages, dirs, err := metrics.StageEnds(rec)
	if err != nil {
		return 0, err
	}
	var statics []metrics.Static
	built := 0
	for i, k := range stages {
		if len(only) > 0 && !slices.Contains(only, k) {
			continue
		}
		keep := filepath.Join(rec, "testability", strconv.Itoa(k))
		transcript := filepath.Join(keep, "transcript.jsonl")
		if _, err := os.Stat(transcript); err != nil {
			continue
		}
		out := filepath.Join(keep, "rebuilt")
		if !check {
			out = filepath.Join(keep, "written")
		}
		if _, err := os.Stat(out); err == nil {
			continue
		}
		if statics == nil {
			script, _ := filepath.Abs(filepath.Join(harness, "metrics", "static.mjs"))
			if statics, err = metrics.RunStatic(env.AgentImage, script, dirs); err != nil {
				return built, err
			}
		}
		var body []string
		for _, f := range statics[i].Files {
			body = append(body, f.Path)
		}
		if err := stage(dirs[i], body, transcript, out, allow, proxy); err != nil {
			return built, fmt.Errorf("stage %d: %w", k, err)
		}
		if !check {
			if err := os.WriteFile(filepath.Join(keep, "rebuilt.txt"), []byte("rebuilt from transcript.jsonl by cmd/rebuild (G157, DR-136)\n"), 0o644); err != nil {
				return built, err
			}
		}
		built++
	}
	return built, nil
}

// stage rebuilds one stage's tests into out.
func stage(src string, body []string, transcript, out string, allow, proxy []string) error {
	f, err := os.Open(transcript)
	if err != nil {
		return err
	}
	actions, start, err := rebuild.Actions(f)
	f.Close()
	if err != nil {
		return err
	}
	scratch, err := os.MkdirTemp("", "rebuild-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	prepared := filepath.Join(scratch, "prepared")
	if err := testability.Prepare(src, body, prepared); err != nil {
		return err
	}
	tr, err := env.Up(env.LocalDocker, allow, proxy)
	if err != nil {
		return err
	}
	defer tr.Down()
	if err := env.CopyIn(tr.Agent, prepared, env.WorkDir); err != nil {
		return err
	}
	if err := rebuild.Replay(box{tr}, actions, start); err != nil {
		return err
	}
	tmp := out + ".tmp"
	_ = os.RemoveAll(tmp)
	if err := tr.CopyOut(env.WorkDir, tmp); err != nil {
		return err
	}
	for _, d := range []string{"node_modules", ".git"} {
		if err := os.RemoveAll(filepath.Join(tmp, d)); err != nil {
			return err
		}
	}
	return os.Rename(tmp, out)
}

// box is the agent container of a trial environment.
type box struct{ tr *env.Trial }

func (b box) Run(cmd string, timeout time.Duration, vars []string) {
	args := []string{"exec", "-w", env.WorkDir}
	for _, v := range vars {
		args = append(args, "-e", v)
	}
	args = append(args, b.tr.Agent, "timeout", strconv.Itoa(int(timeout.Seconds())), "bash", "-c", cmd)
	_, _ = b.tr.Docker(args...)
}

func (b box) Read(rel string) (string, error) {
	return b.tr.Docker("exec", b.tr.Agent, "cat", env.WorkDir+"/"+rel)
}

func (b box) Put(rel, content string) error {
	return env.PutFiles(b.tr.Agent, map[string][]byte{rel: []byte(content)})
}

func readDomains(path string) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		if f := strings.Fields(strings.SplitN(line, "#", 2)[0]); len(f) > 0 {
			out = append(out, f[0])
		}
	}
	return out
}
