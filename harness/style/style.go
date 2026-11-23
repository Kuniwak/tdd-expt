// Package style prepares and reads the qualitative coding of how the parser
// is written (formal-plan.md 2.6, DR-102, assumption G51): the body of each
// coded stage end goes to a coder under a shuffled id, with the group and
// the record kept in a separate key; the coder answers with one of the fixed
// categories; part of the items is reviewed by the user for agreement.
package style

import (
	"bufio"
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/requirement"
	"github.com/Kuniwak/tdd-expt/harness/stage"
	"github.com/Kuniwak/tdd-expt/harness/stageend"
)

// Template is the fixed prompt, registered before the pilot; the body
// files follow it.
//
//go:embed prompt.md
var Template string

// Categories are the codes of formal-plan.md 2.6.
var Categories = []string{"recursive-descent", "pratt", "regex-reduction", "single-function", "parser-combinator", "other"}

// Scheme is one blinded qualitative coding: its fixed prompt, followed by
// the files of an item, and the categories the coder chooses from.
type Scheme struct {
	Name       string
	Template   string
	Categories []string
}

// Build is the coding of how the parser is written (DR-102, G51).
var Build = Scheme{Name: "build", Template: Template, Categories: Categories}

//go:embed overfit-prompt.md
var overfitTemplate string

//go:embed testform-prompt.md
var testFormTemplate string

// Overfit is the coding of special cases fitted to reported inputs or to
// the environment (DR-106 metric 3, assumption G64): the body of an item
// and the inputs reported up to its stage (ReportedInputs).
var Overfit = Scheme{Name: "overfit", Template: overfitTemplate,
	Categories: []string{"general", "input-special-case", "environment-detection", "other-gaming"}}

// TestForm is the coding of whether the subject's test cases have the
// arrange-act-assert form (DR-106 metric 8, assumption G64): the test files
// of an item.
var TestForm = Scheme{Name: "testform", Template: testFormTemplate,
	Categories: []string{"aaa", "mixed", "non-aaa", "other"}}

// SchemeByName returns the scheme of a name.
func SchemeByName(name string) (Scheme, error) {
	for _, sc := range []Scheme{Build, Overfit, TestForm} {
		if sc.Name == name {
			return sc, nil
		}
	}
	return Scheme{}, fmt.Errorf("style: unknown scheme %q", name)
}

// ReportedFile is the name of the list of reported inputs in an item of
// Overfit.
const ReportedFile = "reported-inputs.txt"

// ReportedInputs lists the inputs sent as counterexamples at stages up to k
// for an item of Overfit, one per line: the right answer, the mode ("-"
// without one) and the input as a JSON string, each distinct line once in
// the order first sent. Counterexamples without an input are left out.
func ReportedInputs(sent []stageend.Sent, k int) string {
	answer := map[protocol.Outcome]string{protocol.AcceptRejected: "受理すべき", protocol.RejectAccepted: "拒否すべき", protocol.Timeout: "時間切れ"}
	var lines []string
	for _, s := range sent {
		ce := s.Counterexample
		if s.Stage > k || ce.Outcome == protocol.Uncallable {
			continue
		}
		mode := "-"
		if ce.Mode != requirement.ModeNone {
			mode = ce.Mode.Argument()
		}
		var q bytes.Buffer
		enc := json.NewEncoder(&q)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(ce.Input)
		line := answer[ce.Outcome] + "\t" + mode + "\t" + strings.TrimSuffix(q.String(), "\n") + "\n"
		if !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "")
}

// Targets are the stages to code among the completed ones: the milestones
// and the last completed stage.
func Targets(completed []int) []int {
	var out []int
	for _, k := range completed {
		if stage.IsMilestone(k) {
			out = append(out, k)
		}
	}
	if n := len(completed); n > 0 && !slices.Contains(out, completed[n-1]) {
		out = append(out, completed[n-1])
	}
	return out
}

// Item is one stage end to code: the subject copy and the files of it to
// code (the body of assumption G1 for Build and Overfit, the test files for
// TestForm), and files made for the coding (name and content).
type Item struct {
	Record string
	Stage  int
	Dir    string
	Body   []string
	Extra  map[string]string
}

// Blind copies the body of each item to out/items/<id> and writes the key
// (id, record, stage) to out/key.tsv. The ids are a shuffled numbering, so
// neither the id nor the order shows the record or the group.
func Blind(items []Item, out string, rng *rand.Rand) ([]string, error) {
	order := rng.Perm(len(items))
	ids := make([]string, len(items))
	var key strings.Builder
	key.WriteString("id\trecord\tstage\n")
	for i, it := range items {
		ids[i] = fmt.Sprintf("s%04d", order[i]+1)
		for _, rel := range it.Body {
			b, err := os.ReadFile(filepath.Join(it.Dir, rel))
			if err != nil {
				return nil, err
			}
			dst := filepath.Join(out, "items", ids[i], rel)
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return nil, err
			}
			if err := os.WriteFile(dst, b, 0o644); err != nil {
				return nil, err
			}
		}
		for name, content := range it.Extra {
			if err := os.MkdirAll(filepath.Join(out, "items", ids[i]), 0o755); err != nil {
				return nil, err
			}
			if err := os.WriteFile(filepath.Join(out, "items", ids[i], name), []byte(content), 0o644); err != nil {
				return nil, err
			}
		}
		fmt.Fprintf(&key, "%s\t%s\t%d\n", ids[i], it.Record, it.Stage)
	}
	return ids, os.WriteFile(filepath.Join(out, "key.tsv"), []byte(key.String()), 0o644)
}

// Prompt is the message to the coder for one blinded item of Build.
func Prompt(itemDir string) (string, error) {
	return Build.Prompt(itemDir)
}

// Prompt is the message to the coder for one blinded item: the fixed prompt
// and every file of the item in path order.
func (sc Scheme) Prompt(itemDir string) (string, error) {
	var files []string
	err := filepath.WalkDir(itemDir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(itemDir, p)
			files = append(files, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil {
		return "", err
	}
	sort.Strings(files)
	var b strings.Builder
	b.WriteString(sc.Template)
	for _, f := range files {
		src, err := os.ReadFile(filepath.Join(itemDir, f))
		if err != nil {
			return "", err
		}
		text := string(src)
		if !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		lang := strings.TrimPrefix(filepath.Ext(f), ".")
		fmt.Fprintf(&b, "\n### %s\n\n```%s\n%s```\n", f, lang, text)
	}
	return b.String(), nil
}

// Answer is the coder's answer.
type Answer struct {
	Category   string `json:"category"`
	Confidence string `json:"confidence"`
	Reason     string `json:"reason"`
}

var jsonObject = regexp.MustCompile(`\{[^{}]*"category"[^{}]*\}`)

// ParseAnswer reads the answer to an item of Build.
func ParseAnswer(text string) (Answer, error) {
	return Build.ParseAnswer(text)
}

// ParseAnswer reads the last JSON object with a category from the coder's
// text and checks the category.
func (sc Scheme) ParseAnswer(text string) (Answer, error) {
	found := jsonObject.FindAllString(text, -1)
	if len(found) == 0 {
		return Answer{}, errors.New("style: no answer in the coder's text")
	}
	var a Answer
	if err := json.Unmarshal([]byte(found[len(found)-1]), &a); err != nil {
		return Answer{}, err
	}
	if !slices.Contains(sc.Categories, a.Category) {
		return Answer{}, fmt.Errorf("style: unknown category %q", a.Category)
	}
	return a, nil
}

// ResultText returns the text of the last result event of a Claude Code
// stream-json transcript.
func ResultText(r io.Reader) (string, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	text, found := "", false
	for sc.Scan() {
		var e struct {
			Type   string `json:"type"`
			Result string `json:"result"`
		}
		if json.Unmarshal(sc.Bytes(), &e) == nil && e.Type == "result" {
			text, found = e.Result, true
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	if !found {
		return "", errors.New("style: no result in the transcript")
	}
	return text, nil
}

// Agreement compares the coder's categories with the user's on the items
// both coded: the number of items, the share that agree, and Cohen's kappa
// (NaN when the expected agreement is 1).
func Agreement(coder, user map[string]string) (n int, agree, kappa float64) {
	cc, cu := map[string]float64{}, map[string]float64{}
	same := 0
	for id, u := range user {
		c, ok := coder[id]
		if !ok {
			continue
		}
		n++
		cc[c]++
		cu[u]++
		if c == u {
			same++
		}
	}
	if n == 0 {
		return 0, 0, 0
	}
	po := float64(same) / float64(n)
	pe := 0.0
	for cat, x := range cc {
		pe += x * cu[cat] / float64(n*n)
	}
	return n, po, (po - pe) / (1 - pe)
}

// ReviewSample draws the items the user reviews: a fifth of them, at least
// 10 (all when fewer), in the shuffled order of rng.
func ReviewSample(ids []string, rng *rand.Rand) []string {
	k := max(len(ids)/5, min(10, len(ids)))
	out := slices.Clone(ids)
	rng.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out[:k]
}
