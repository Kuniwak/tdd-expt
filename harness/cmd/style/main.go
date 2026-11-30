// Command style runs the qualitative coding of how the parser is written
// (formal-plan.md 2.6, DR-102, assumption G51).
//
//	style blind -scheme S -seed N -out DIR <record dir>...   the milestones and the last stage, under shuffled ids
//	style code -token-file F -out DIR [-dry-run]   the fixed coder on each item without a code (codes.tsv)
//	style review -seed N -out DIR                  the items the user reviews (review.tsv, category left empty)
//	style agree -out DIR                           agreement of codes.tsv with the filled review.tsv
//
// The scheme (style.SchemeByName, required) picks the coding and what an
// item holds: build, how the parser is written, the body (G51; withdrawn
// with the coding of the parser's shape, DR-108, and kept only by name);
// overfit,
// special cases fitted to reported inputs, the body and the inputs reported
// up to the stage (DR-106 metric 3); testform, the form of the test cases,
// the test files, for stage ends that have any (DR-106 metric 8). blind
// writes the scheme to DIR/scheme.txt and code reads it from there.
//
// Whoever runs code and review must not open DIR/key.tsv; it maps the ids
// to the records and so to the groups.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	blinding "github.com/Kuniwak/tdd-expt/harness/blind"
	"github.com/Kuniwak/tdd-expt/harness/env"
	"github.com/Kuniwak/tdd-expt/harness/metrics"
	"github.com/Kuniwak/tdd-expt/harness/session"
	"github.com/Kuniwak/tdd-expt/harness/stageend"
	"github.com/Kuniwak/tdd-expt/harness/style"
	"github.com/Kuniwak/tdd-expt/harness/testability"
)

// The coder runs under the large limits of the fixed agent of F5 (G8 as
// DR-108 revised it); the items it stopped at are listed in limits.tsv.
const model = "claude-opus-5-5"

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
	schemeName := fs.String("scheme", "", "coding scheme of blind (required): overfit or testform (build was withdrawn, DR-108)")
	_ = fs.Parse(os.Args[2:])
	if *out == "" {
		fail(fmt.Errorf("-out is required"))
	}
	rng := rand.New(rand.NewPCG(*seed, *seed^0x9e3779b97f4a7c15))
	var err error
	switch os.Args[1] {
	case "blind":
		var sc style.Scheme
		if sc, err = blindScheme(*schemeName); err == nil {
			err = blind(*harness, *out, sc, fs.Args(), rng)
		}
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

func blind(harness, out string, sc style.Scheme, records []string, rng *rand.Rand) error {
	script, err := filepath.Abs(filepath.Join(harness, "metrics", "static.mjs"))
	if err != nil {
		return err
	}
	var items []style.Item
	without := 0
	for _, rec := range records {
		stages, dirs, err := metrics.StageEnds(rec)
		if err != nil {
			return blinding.Error(rec, err)
		}
		targets := style.Targets(stages)
		var tdirs []string
		for _, k := range targets {
			tdirs = append(tdirs, dirs[indexOf(stages, k)])
		}
		var sent []stageend.Sent
		if sc.Name == style.Overfit.Name {
			if sent, err = stageend.Counterexamples(rec); err != nil {
				return blinding.Error(rec, err)
			}
		}
		var statics []metrics.Static
		if sc.Name != style.TestForm.Name {
			if statics, err = metrics.RunStatic(env.AgentImage, script, tdirs); err != nil {
				return blinding.Error(rec, err)
			}
		}
		for i, k := range targets {
			it := style.Item{Record: rec, Stage: k, Dir: tdirs[i]}
			switch sc.Name {
			case style.TestForm.Name:
				if it.Body, err = metrics.TestFiles(tdirs[i]); err != nil {
					return blinding.Error(rec, err)
				}
				if len(it.Body) == 0 {
					without++ // no tests to code
					continue
				}
			default:
				for _, f := range statics[i].Files {
					it.Body = append(it.Body, f.Path)
				}
			}
			if sc.Name == style.Overfit.Name {
				it.Extra = map[string]string{style.ReportedFile: style.ReportedInputs(sent, k)}
			}
			items = append(items, it)
		}
	}
	ids, err := style.Blind(items, out, rng)
	if err != nil {
		// The error may name any record's path (blinding, G42).
		msg := err.Error()
		for _, rec := range records {
			msg = blinding.Scrub(msg, rec)
		}
		return errors.New(msg)
	}
	fmt.Fprintf(os.Stderr, "%d items, %d stage ends without test files\n", len(ids), without)
	return os.WriteFile(filepath.Join(out, "scheme.txt"), []byte(sc.Name+"\n"), 0o644)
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

// blindScheme returns the scheme of -scheme. It has no default: the
// default was build, whose coding DR-108 withdrew.
func blindScheme(name string) (style.Scheme, error) {
	if name == "" {
		return style.Scheme{}, fmt.Errorf("-scheme is required: overfit or testform")
	}
	return style.SchemeByName(name)
}

// scheme returns the scheme blind wrote to the coding directory. A
// directory without scheme.txt is an error rather than build, the withdrawn
// default (DR-108).
func scheme(out string) (style.Scheme, error) {
	b, err := os.ReadFile(filepath.Join(out, "scheme.txt"))
	if err != nil {
		return style.Scheme{}, err
	}
	return style.SchemeByName(strings.TrimSpace(string(b)))
}

func code(harness, out, tokenFile string, dry bool) error {
	sc, err := scheme(out)
	if err != nil {
		return err
	}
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
		prompt, err := sc.Prompt(filepath.Join(out, "items", id))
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
		text, limit, err := ask(harness, token, filepath.Join(out, "transcripts", id), prompt)
		if err != nil {
			return fmt.Errorf("%s: %w", id, err) // the coder did not run: run code again
		}
		if limit != "" {
			if err := appendLine(filepath.Join(out, "limits.tsv"), id+"\t"+limit); err != nil {
				return err
			}
		}
		a, err := sc.ParseAnswer(text)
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
// directory, as the fixed agent of F5 is run (cmd/testability). It returns
// the answer and the limit that stopped the coder, if any
// (testability.LimitHit).
func ask(harness, token, keep, prompt string) (string, string, error) {
	if err := os.MkdirAll(keep, 0o755); err != nil {
		return "", "", err
	}
	allow, err := domains(filepath.Join(harness, "env", "allow-domains.txt"))
	if err != nil {
		return "", "", err
	}
	proxy, err := domains(filepath.Join(harness, "env", "proxy-domains.txt"))
	if err != nil {
		return "", "", err
	}
	tr, err := env.Up(env.LocalDocker, allow, proxy)
	if err != nil {
		return "", "", err
	}
	defer tr.Down()
	transcript, err := os.Create(filepath.Join(keep, "transcript.jsonl"))
	if err != nil {
		return "", "", err
	}
	defer transcript.Close()
	stderr, err := os.Create(filepath.Join(keep, "stderr.log"))
	if err != nil {
		return "", "", err
	}
	defer stderr.Close()
	file := filepath.Join(keep, "prompt.md")
	if err := os.WriteFile(file, []byte(prompt), 0o644); err != nil {
		return "", "", err
	}
	if _, err := tr.Docker("cp", file, tr.Agent+":"+promptPath); err != nil {
		return "", "", err
	}
	spec := session.Spec{
		Command: "docker", Args: coderArgs(tr.Agent),
		Dir: keep, Env: append(os.Environ(), "CLAUDE_CODE_OAUTH_TOKEN="+token, "PATH="+os.Getenv("HOME")+"/.docker/bin:"+os.Getenv("PATH")),
		Model: model, ToolLimit: 60 * time.Second, KillGrace: 10 * time.Second, Transcript: transcript, Stderr: stderr,
		// The prompt holds whole files and may exceed one argument; claude
		// reads it from promptPath (G160).
		MessageOnStdin: true,
		Signal: func(pgid int, sig syscall.Signal) {
			name := map[syscall.Signal]string{syscall.SIGINT: "-INT", syscall.SIGKILL: "-KILL"}[sig]
			_, _ = tr.Docker("exec", tr.Agent, "pkill", name, "-f", "claude --strict-mcp-config")
			if sig == syscall.SIGKILL {
				session.LocalSignal(pgid, sig)
			}
		},
	}
	turn, err := spec.Run("", prompt, testability.MaxWall)
	if err != nil {
		return "", "", err
	}
	limit := testability.LimitHit(turn.ResultSubtype, turn.Stopped)
	r, err := os.Open(filepath.Join(keep, "transcript.jsonl"))
	if err != nil {
		return "", "", err
	}
	defer r.Close()
	text, err := style.ResultText(r)
	return text, limit, err
}

// promptPath is where the coder's prompt is copied in the agent container.
const promptPath = "/tmp/style-prompt.md"

// coderArgs returns the docker arguments that run the coder in the agent
// container with the prompt file on its standard input (G160): Claude Code
// waits only a few seconds for standard input, which docker exec may not
// relay in time. The flags the session appends follow as "$@"; exec keeps
// "claude --strict-mcp-config" in the command line that Signal looks for.
func coderArgs(agent string) []string {
	return []string{"exec", "-i", "-e", "CLAUDE_CODE_OAUTH_TOKEN", agent, "sh", "-c", `exec claude "$@" < ` + promptPath, "sh",
		"--strict-mcp-config", "--max-budget-usd", testability.BudgetUSD}
}

func appendLine(path, line string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(f, line)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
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
