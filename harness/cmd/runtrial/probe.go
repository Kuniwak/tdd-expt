package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Kuniwak/tdd-expt/harness/cost"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/env"
)

// probe lists what is loaded into the agent before the first turn
// (formal-plan.md 3.6): the init event of a Claude Code run in the same
// container and flags (killed before any model call), and the files of the
// agent's home and working directory. It compares the list with the
// baseline of the group, writing the baseline when there is none yet.
func (r *run) probe(tr *env.Trial) error {
	// The files are listed before Claude Code starts: they are what it
	// loads, and it writes files of its own (timestamped backups) on start.
	files, err := tr.Docker("exec", tr.Agent, "sh", "-c", "cd /home/dev && find .claude work -path work/.git -prune -o -type f -print | sort")
	if err != nil {
		return err
	}
	cmd := exec.Command("docker", "exec", "-i", "-e", "CLAUDE_CODE_OAUTH_TOKEN", "-e", subagentModel(r.model), tr.Agent, "claude", "--strict-mcp-config",
		"-p", "--output-format", "stream-json", "--verbose", "--model", r.model, "--dangerously-skip-permissions", "--no-session-persistence", "--", "probe")
	cmd.Env = append(os.Environ(), "CLAUDE_CODE_OAUTH_TOKEN="+r.token, "PATH="+os.Getenv("HOME")+"/.docker/bin:"+os.Getenv("PATH"))
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	var init map[string]any
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		var e map[string]any
		if json.Unmarshal(sc.Bytes(), &e) == nil && e["type"] == "system" && e["subtype"] == "init" {
			init = e
			break
		}
	}
	_, _ = tr.Docker("exec", tr.Agent, "pkill", "-KILL", "-f", "claude --strict-mcp-config")
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if init == nil {
		return fmt.Errorf("probe: no init event")
	}
	got := map[string]any{}
	for _, k := range []string{"tools", "mcp_servers", "slash_commands", "model", "permissionMode", "agents", "skills", "plugins", "output_style", "claude_code_version"} {
		if v, ok := init[k]; ok {
			got[k] = v
		}
	}
	got["files"] = strings.Fields(files)
	b, _ := json.MarshalIndent(got, "", "  ")
	if err := os.WriteFile(r.path("probe.json"), b, 0o644); err != nil {
		return err
	}
	return checkBaseline(r.baseline(), b)
}

// checkBaseline compares a probe with the baseline in the file base,
// writing the baseline when there is none yet. Its errors do not name the
// file: the baseline is the group's (probe-baseline-T.json or -C.json), and
// the error goes to summary.json and the trial's .out file, which the
// fault classification reads (blinding, G42).
func checkBaseline(base string, b []byte) error {
	want, err := os.ReadFile(base)
	if os.IsNotExist(err) {
		if err := os.WriteFile(base, b, 0o644); err != nil {
			return fmt.Errorf("probe: write the baseline: %w", withoutPath(err))
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("probe: read the baseline: %w", withoutPath(err))
	}
	if diff := compareProbe(want, b); diff != "" {
		return fmt.Errorf("probe: differs from the baseline: %s", diff)
	}
	return nil
}

// withoutPath returns the error of a file operation without its path.
func withoutPath(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return fmt.Errorf("%s: %w", pe.Op, pe.Err)
	}
	return err
}

func compareProbe(want, got []byte) string {
	var w, g map[string]any
	if json.Unmarshal(want, &w) != nil || json.Unmarshal(got, &g) != nil {
		return "malformed probe"
	}
	var diffs []string
	for k := range w {
		wb, _ := json.Marshal(w[k])
		gb, _ := json.Marshal(g[k])
		if string(wb) != string(gb) {
			diffs = append(diffs, k)
		}
	}
	for k := range g {
		if _, ok := w[k]; !ok {
			diffs = append(diffs, k)
		}
	}
	sort.Strings(diffs)
	return strings.Join(diffs, ", ")
}

// baseline is the file of the probe's baseline: the group's, and for a
// subject model other than Opus 5.5 the group's of that model, whose probe
// names another model (G48).
func (r *run) baseline() string {
	name := "probe-baseline-" + r.group
	if r.model != cost.DefaultModel {
		name += "-" + r.model
	}
	return filepath.Join(r.harness, "env", name+".json")
}
