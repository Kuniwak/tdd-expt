// Command style runs the qualitative coding of how the parser is written
// (formal-plan.md 2.6, DR-102, assumption G51).
//
//	style blind -seed N -out DIR <record dir>...   body of the milestones and the last stage, under shuffled ids
//	style code -token-file F -out DIR [-dry-run]   the fixed coder on each item without a code (codes.tsv)
//	style review -seed N -out DIR                  the items the user reviews (review.tsv, category left empty)
//	style agree -out DIR                           agreement of codes.tsv with the filled review.tsv
//
// Whoever runs code and review must not open DIR/key.tsv; it maps the ids
// to the records and so to the groups.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/env"
	"github.com/Kuniwak/tdd-expt/harness/metrics"
	"github.com/Kuniwak/tdd-expt/harness/session"
	"github.com/Kuniwak/tdd-expt/harness/style"
)

const (
	model   = "claude-opus-5-5"
	budget  = "1"
	maxWall = 20 * time.Minute
)

func main() {
	if len(os.Args) < 2 {
		fail(fmt.Errorf("usage: style blind|code|review|agree [flags]"))
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	out := fs.String("out", "", "coding directory")
	seed := fs.Uint64("seed", 1, "seed of the shuffling")
	harness := fs.String("harness", ".", "harness module directory")
	tokenFile := fs.String("token-file", "", "file holding CLAUDE_CODE_OAUTH_TOKEN")
	dry := fs.Bool("dry-run", false, "write the prompts to DIR/prompts instead of running the coder")
	_ = fs.Parse(os.Args[2:])
	if *out == "" {
		fail(fmt.Errorf("-out is required"))
	}
	rng := rand.New(rand.NewPCG(*seed, *seed^0x9e3779b97f4a7c15))
	var err error
	switch os.Args[1] {
	case "blind":
		err = blind(*harness, *out, fs.Args(), rng)
	case "code":
		err = code(*harness, *out, *tokenFile, *dry)
	case "review":
		err = review(*out, rng)
	case "agree":
		err = agree(*out)
	default:
		err = fmt.Errorf("unknown subcommand %q", os.Args[1])
	}
	if err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(2)
}

func blind(harness, out string, records []string, rng *rand.Rand) error {
	script, err := filepath.Abs(filepath.Join(harness, "metrics", "static.mjs"))
	if err != nil {
		return err
	}
	var items []style.Item
	for _, rec := range records {
		stages, dirs, err := metrics.StageEnds(rec)
		if err != nil {
			return err
		}
		targets := style.Targets(stages)
		var tdirs []string
		for _, k := range targets {
			tdirs = append(tdirs, dirs[indexOf(stages, k)])
		}
		statics, err := metrics.RunStatic(env.AgentImage, script, tdirs)
		if err != nil {
			return err
		}
		for i, k := range targets {
			it := style.Item{Record: rec, Stage: k, Dir: tdirs[i]}
			for _, f := range statics[i].Files {
				it.Body = append(it.Body, f.Path)
			}
			items = append(items, it)
		}
	}
	ids, err := style.Blind(items, out, rng)
	fmt.Fprintf(os.Stderr, "%d items\n", len(ids))
	return err
}

func indexOf(xs []int, x int) int {
	for i, v := range xs {
		if v == x {
			return i
		}
	}
	return -1
}

func itemIDs(out string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(out, "items"))
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		if e.IsDir() {
			ids = append(ids, e.Name())
		}
	}
	sort.Strings(ids)
	return ids, nil
}

// readTSV reads the first two columns of a TSV with a header, skipping rows
// whose second column is empty.
func readTSV(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	m := map[string]string{}
	sc := bufio.NewScanner(f)
	for first := true; sc.Scan(); first = false {
		cols := strings.Split(sc.Text(), "\t")
		if first || len(cols) < 2 || strings.TrimSpace(cols[1]) == "" {
			continue
		}
		m[cols[0]] = strings.TrimSpace(cols[1])
	}
	return m, sc.Err()
}

func code(harness, out, tokenFile string, dry bool) error {
	ids, err := itemIDs(out)
	if err != nil {
		return err
	}
	codesPath := filepath.Join(out, "codes.tsv")
	done, err := readTSV(codesPath)
	if os.IsNotExist(err) {
		done, err = map[string]string{}, os.WriteFile(codesPath, []byte("id\tcategory\tconfidence\treason\n"), 0o644)
	}
	if err != nil {
		return err
	}
	var token string
	if !dry {
		b, err := os.ReadFile(tokenFile)
		if err != nil {
			return err
		}
		token = strings.TrimSpace(string(b))
	}
	for _, id := range ids {
		if _, ok := done[id]; ok {
			continue
		}
		prompt, err := style.Prompt(filepath.Join(out, "items", id))
		if err != nil {
			return err
		}
		if dry {
			if err := os.MkdirAll(filepath.Join(out, "prompts"), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(out, "prompts", id+".md"), []byte(prompt), 0o644); err != nil {
				return err
			}
			continue
		}
		text, err := ask(harness, token, filepath.Join(out, "transcripts", id), prompt)
		if err != nil {
			return fmt.Errorf("%s: %w", id, err) // the coder did not run: run code again
		}
		a, err := style.ParseAnswer(text)
		if err != nil {
			// The coder answered outside the categories: recorded, not asked
			// again (assumption G51).
			a = style.Answer{Category: "unclassified", Reason: err.Error()}
		}
		f, err := os.OpenFile(codesPath, os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(f, "%s\t%s\t%s\t%s\n", id, a.Category, a.Confidence, strings.NewReplacer("\t", " ", "\n", " ").Replace(a.Reason))
		f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// ask runs the fixed coder in a fresh agent container with an empty working
// directory, as the fixed agent of F5 is run (cmd/testability).
func ask(harness, token, keep, prompt string) (string, error) {
	if err := os.MkdirAll(keep, 0o755); err != nil {
		return "", err
	}
	allow, err := domains(filepath.Join(harness, "env", "allow-domains.txt"))
	if err != nil {
		return "", err
	}
	proxy, err := domains(filepath.Join(harness, "env", "proxy-domains.txt"))
	if err != nil {
		return "", err
	}
	tr, err := env.Up(env.LocalDocker, allow, proxy)
	if err != nil {
		return "", err
	}
	defer tr.Down()
	transcript, err := os.Create(filepath.Join(keep, "transcript.jsonl"))
	if err != nil {
		return "", err
	}
	defer transcript.Close()
	stderr, err := os.Create(filepath.Join(keep, "stderr.log"))
	if err != nil {
		return "", err
	}
	defer stderr.Close()
	spec := session.Spec{
		Command: "docker", Args: []string{"exec", "-i", "-e", "CLAUDE_CODE_OAUTH_TOKEN", tr.Agent, "claude", "--strict-mcp-config", "--max-budget-usd", budget},
		Dir: keep, Env: append(os.Environ(), "CLAUDE_CODE_OAUTH_TOKEN="+token, "PATH="+os.Getenv("HOME")+"/.docker/bin:"+os.Getenv("PATH")),
		Model: model, ToolLimit: 60 * time.Second, KillGrace: 10 * time.Second, Transcript: transcript, Stderr: stderr,
		Signal: func(pgid int, sig syscall.Signal) {
			name := map[syscall.Signal]string{syscall.SIGINT: "-INT", syscall.SIGKILL: "-KILL"}[sig]
			_, _ = tr.Docker("exec", tr.Agent, "pkill", name, "-f", "claude --strict-mcp-config")
			if sig == syscall.SIGKILL {
				session.LocalSignal(pgid, sig)
			}
		},
	}
	if _, err := spec.Run("", prompt, maxWall); err != nil {
		return "", err
	}
	r, err := os.Open(filepath.Join(keep, "transcript.jsonl"))
	if err != nil {
		return "", err
	}
	defer r.Close()
	return style.ResultText(r)
}

func domains(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		if f := strings.Fields(strings.SplitN(line, "#", 2)[0]); len(f) > 0 {
			out = append(out, f[0])
		}
	}
	return out, nil
}

func review(out string, rng *rand.Rand) error {
	ids, err := itemIDs(out)
	if err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("id\tcategory\n")
	for _, id := range style.ReviewSample(ids, rng) {
		b.WriteString(id + "\t\n")
	}
	return os.WriteFile(filepath.Join(out, "review.tsv"), []byte(b.String()), 0o644)
}

func agree(out string) error {
	coder, err := readTSV(filepath.Join(out, "codes.tsv"))
	if err != nil {
		return err
	}
	user, err := readTSV(filepath.Join(out, "review.tsv"))
	if err != nil {
		return err
	}
	n, a, k := style.Agreement(coder, user)
	fmt.Printf("reviewed %d, agreement %.3f, kappa %.3f\n", n, a, k)
	return nil
}
