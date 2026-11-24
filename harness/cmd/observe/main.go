// Command observe prints, pooled over both groups, the pilot observations of
// formal-plan.md 3.3 that come from the records (assumptions-goal2.md G25):
// context length per turn, automatic compactions, mentions of the recording
// machinery, denied npm fetches, snapshot hook times, interventions, usage
// limits and the resumes after them, Claude Code's API retries, the time of one call of parse, and the
// peak work directory. It prints no group labels and no costs.
// Usage: observe [-list-mentions] <runs dir>
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Kuniwak/tdd-expt/harness/blind"
	"github.com/Kuniwak/tdd-expt/harness/dataset"
	"github.com/Kuniwak/tdd-expt/harness/layout"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
)

// machinery are the names of the recording machinery visible inside the
// subject's container (env, the snapshot hook).
var machinery = []string{".harness", "snap.git", "hook-times", "snapshot.sh", "PostToolUse"}

type event struct {
	Type            string  `json:"type"`
	Subtype         string  `json:"subtype"`
	ParentToolUseID *string `json:"parent_tool_use_id"`
	Message         struct {
		ID    string `json:"id"`
		Usage *struct {
			Input       int64 `json:"input_tokens"`
			CacheRead   int64 `json:"cache_read_input_tokens"`
			CacheCreate int64 `json:"cache_creation_input_tokens"`
		} `json:"usage"`
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	} `json:"message"`
}

func main() {
	listMentions := flag.Bool("list-mentions", false, "also name the trials mentioning the recording machinery (only after the pilot's decision and parameters, G25)")
	flag.Parse()
	runs := flag.Arg(0)
	f, err := os.Open(filepath.Join(runs, "done.txt"))
	if err != nil {
		fail(err)
	}
	accepted, err := dataset.ReadDone(f)
	f.Close()
	if err != nil {
		fail(err)
	}
	r, err := collect(runs, accepted)
	if err != nil {
		fail(err)
	}
	contexts, trials, o := r.contexts, r.trials, r.o
	sort.Slice(contexts, func(i, j int) bool { return contexts[i] < contexts[j] })
	q := func(p float64) int64 {
		if len(contexts) == 0 {
			return 0
		}
		return contexts[int(p*float64(len(contexts)-1))]
	}
	fmt.Printf("trials %d, turns %d\n", trials, len(contexts))
	fmt.Printf("largest input of one API call per turn (tokens): median %d, 90%% %d, max %d\n", q(0.5), q(0.9), q(1))
	fmt.Println(compactionLines(r))
	fmt.Println(mentionLine(r, *listMentions))
	o.print()
}

// mentionLine reports the trials mentioning the recording machinery: their
// count, and their names (pair and attempt, no group) only when list is set.
// During the pilot only the count is looked at; the trials are read after
// the decision and the parameters (G25, the runbook's blinding rules).
func mentionLine(r pooled, list bool) string {
	line := fmt.Sprintf("trials mentioning the recording machinery: %d", r.mentions)
	if list {
		line += fmt.Sprintf(" %v", r.mentionTrials)
	}
	return line
}

// pooled is what observe reads from the records, pooled over both groups.
type pooled struct {
	contexts                      []int64
	compactions, mentions, trials int
	mentionTrials                 []string
	// drops counts the falls of the main agent's context to below half
	// its peak without a compaction event, in dropTrials trials; subtypes
	// counts the system events other than init and the compactions.
	drops, dropTrials int
	subtypes          map[string]int
	o                 others
}

// collect reads both trials of each accepted pair.
func collect(runs string, accepted []dataset.Accepted) (pooled, error) {
	var r pooled
	for _, a := range accepted {
		recs, err := layout.Records(layout.Attempt(runs, a.Pair, a.Attempt))
		if err != nil {
			return pooled{}, err
		}
		for _, rec := range recs {
			if err := r.add(rec, filepath.Join("pair"+a.Pair, a.Attempt)); err != nil {
				return pooled{}, blind.Error(rec, err) // blinding, G42
			}
		}
	}
	return r, nil
}

// add reads one record; name is the record without its group label.
func (r *pooled) add(rec, name string) error {
	r.trials++
	if err := r.o.add(rec); err != nil {
		return err
	}
	tf, err := os.Open(filepath.Join(rec, "transcript.jsonl"))
	if err != nil {
		return err
	}
	defer tf.Close()
	t, _ := scanTranscript(tf) // as before, a transcript is read as far as it can be
	r.compactions += t.compactions
	r.drops += t.drops
	if t.drops > 0 {
		r.dropTrials++
	}
	for k, n := range t.subtypes {
		if r.subtypes == nil {
			r.subtypes = map[string]int{}
		}
		r.subtypes[k] += n
	}
	r.contexts = append(r.contexts, t.contexts...)
	found := t.mention
	if found {
		r.mentions++
		// The record is named without its group label.
		r.mentionTrials = append(r.mentionTrials, name)
	}
	return nil
}

// transcript is what observe reads from one trial's stream-json transcript.
type transcript struct {
	contexts    []int64 // the largest input of one API call per turn
	compactions int
	mention     bool // the recording machinery is mentioned
	// drops counts the API calls of the main agent whose input fell to
	// below half the peak since the start or the last compaction event: a
	// compaction whose event has another shape than the one counted
	// (assumption G86). subtypes counts the other system events.
	drops    int
	subtypes map[string]int
}

// isDrop tells a fall of the context to below half its peak.
func isDrop(ctx, peak int64) bool { return 2*ctx < peak }

// scanTranscript reads a stream-json transcript. Errors of reading are
// returned; a line that is not JSON is skipped.
func scanTranscript(tf io.Reader) (transcript, error) {
	var t transcript
	sc := bufio.NewScanner(tf)
	sc.Buffer(make([]byte, 1<<20), 1<<28)
	var turnMax, peak int64
	t.subtypes = map[string]int{}
	for sc.Scan() {
		var e event
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		switch {
		case e.Type == "system" && strings.Contains(e.Subtype, "compact"):
			t.compactions++
			peak = 0
		case e.Type == "system" && e.Subtype != "init":
			t.subtypes[e.Subtype]++
		case e.Type == "assistant" && e.Message.Usage != nil:
			u := e.Message.Usage
			ctx := u.Input + u.CacheRead + u.CacheCreate
			turnMax = max(turnMax, ctx)
			// A message Claude Code makes without an API call (model
			// <synthetic>, such as an error it reports) has a usage of 0
			// and says nothing of the context.
			if e.ParentToolUseID == nil && ctx > 0 {
				if isDrop(ctx, peak) {
					t.drops++
					peak = ctx
				}
				peak = max(peak, ctx)
			}
			for _, c := range e.Message.Content {
				text := c.Text + string(c.Input)
				for _, m := range machinery {
					if strings.Contains(text, m) {
						t.mention = true
					}
				}
			}
		case e.Type == "result":
			t.contexts = append(t.contexts, turnMax)
			turnMax = 0
		}
	}
	return t, sc.Err()
}

// compactionLines reports the automatic compactions and tells a count of 0
// from a compaction whose event was not recognized: the context of the
// main agent falling to below half its peak without a compaction event.
func compactionLines(r pooled) string {
	line := fmt.Sprintf("automatic compactions: %d", r.compactions)
	if r.drops == 0 {
		if r.compactions == 0 {
			line += " (no fall of the context to below half its peak either)"
		}
		return line
	}
	keys := slices.Sorted(maps.Keys(r.subtypes))
	seen := make([]string, len(keys))
	for i, k := range keys {
		seen[i] = fmt.Sprintf("%s %d", k, r.subtypes[k])
	}
	return line + fmt.Sprintf("\nnote: the context fell to below half its peak without a compaction event %d time(s) in %d trial(s); "+
		"a compaction may have an event of another shape than a system subtype containing \"compact\" and is then not counted here, "+
		"in cmd/compliance or in cmd/reading. Other system subtypes seen: [%s]", r.drops, r.dropTrials, strings.Join(seen, ", "))
}

// others pools the observations that come from the records besides the
// transcript.
type others struct {
	denied, interventions, limits int
	// unknownResets and resumes pool the usage limits without a reset
	// time and the resumes after a usage limit, and maxResumes is the most
	// resumes of one trial (G127).
	unknownResets, resumes, maxResumes int
	hooks, parses                      []time.Duration
	peakKB, peakInodes                 int64
	// turns and wall pool the turns and their wall-clock time; retries
	// holds the retry time of each turn with retries, and trialRetries
	// the retry time of each trial (G115).
	turns                 int
	wall                  time.Duration
	retries, trialRetries []time.Duration
}

// addTurns pools the turns of one trial.
func (o *others) addTurns(s turnStats) {
	o.interventions += s.interventions
	o.limits += s.limits
	o.unknownResets += s.unknownResets
	o.resumes += s.resumes
	o.maxResumes = max(o.maxResumes, s.resumes)
	o.turns += s.turns
	o.wall += s.wall
	o.retries = append(o.retries, s.retries...)
	var sum time.Duration
	for _, d := range s.retries {
		sum += d
	}
	o.trialRetries = append(o.trialRetries, sum)
}

// retryLine reports the time of Claude Code's API retries, which the time
// cost leaves out, pooled over both groups: per turn with retries, per
// trial, and in all against the turns' wall-clock time. The retry time of a
// trial bounds the agent's work it may take in (G115).
func (o *others) retryLine() string {
	var total time.Duration
	for _, d := range o.retries {
		total += d
	}
	share := 0.0
	if o.wall > 0 {
		share = 100 * float64(total) / float64(o.wall)
	}
	return fmt.Sprintf("API retries (RetryWait, G115): %d of %d turns; per turn with retries median %v, 90%% %v, max %v; per trial median %v, max %v; total %v, %.1f%% of the turns' wall time",
		len(o.retries), o.turns, quantile(o.retries, 0.5), quantile(o.retries, 0.9), quantile(o.retries, 1),
		quantile(o.trialRetries, 0.5), quantile(o.trialRetries, 1), total, share)
}

// resumeLine reports, pooled over both groups, the usage limits without a
// reset time and the turns resumed after a usage limit, whose messages pile
// up in the conversation while a limit of unknown reset is waited for an
// hour at a time (G127).
func (o *others) resumeLine() string {
	return fmt.Sprintf("usage limits without a reset time (G127): %d turns; turns resumed with %s: %d, per trial max %d",
		o.unknownResets, protocol.Resume, o.resumes, o.maxResumes)
}

func (o *others) add(rec string) error {
	read := func(name string, f func(*os.File) error) error {
		file, err := os.Open(filepath.Join(rec, name))
		if err != nil {
			return err
		}
		defer file.Close()
		return f(file)
	}
	if err := read("npm-proxy.log", func(f *os.File) error {
		n, err := deniedFetches(f)
		o.denied += n
		return err
	}); err != nil {
		return err
	}
	if err := read(filepath.Join("harness", "hook-times.tsv"), func(f *os.File) error {
		d, err := hookDurations(f)
		o.hooks = append(o.hooks, d...)
		return err
	}); err != nil {
		return err
	}
	if err := read("turns.jsonl", func(f *os.File) error {
		s, err := turnCounts(f)
		o.addTurns(s)
		return err
	}); err != nil {
		return err
	}
	if err := read("usage.jsonl", func(f *os.File) error {
		kb, n, err := peakUsage(f)
		o.peakKB, o.peakInodes = max(o.peakKB, kb), max(o.peakInodes, n)
		return err
	}); err != nil {
		return err
	}
	scores, _ := filepath.Glob(filepath.Join(rec, "scoring", "*", "score.json"))
	for _, path := range scores {
		if err := read(strings.TrimPrefix(path, rec+string(filepath.Separator)), func(f *os.File) error {
			d, err := parseDurations(f)
			o.parses = append(o.parses, d...)
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

func (o *others) print() {
	fmt.Printf("denied npm fetches: %d\n", o.denied)
	fmt.Printf("snapshot hooks: %d, time median %v, 90%% %v, max %v\n", len(o.hooks), quantile(o.hooks, 0.5), quantile(o.hooks, 0.9), quantile(o.hooks, 1))
	fmt.Printf("60-second interventions: %d, turns stopped by the usage limit: %d\n", o.interventions, o.limits)
	fmt.Println(o.resumeLine())
	fmt.Println(o.retryLine())
	fmt.Printf("calls of parse: %d, time median %v, 99%% %v, max %v\n", len(o.parses), quantile(o.parses, 0.5), quantile(o.parses, 0.99), quantile(o.parses, 1))
	fmt.Printf("largest work directory: %d KB, %d inodes\n", o.peakKB, o.peakInodes)
}

func quantile(d []time.Duration, p float64) time.Duration {
	if len(d) == 0 {
		return 0
	}
	s := slices.Sorted(slices.Values(d))
	return s[int(p*float64(len(s)-1))]
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(2)
}
