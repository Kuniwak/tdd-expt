// Package overfit detects counterexamples written into the body (DR-106
// metric 3, quantitative part; assumption G63): whether an input the
// harness sent as a counterexample appears in the body of a later stage end
// as a literal, as written or after dropping whitespace.
package overfit

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/stageend"
)

// MinTokens is the number of tokens an input needs to be a candidate: one
// or two tokens ("...", "function(", "module:") are written into any parser
// as syntax, not as a special case.
const MinTokens = 3

func nameChar(r rune) bool {
	return r == '_' || r == '$' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// Tokens counts the maximal runs of name characters and of other
// non-whitespace characters; whitespace separates tokens.
func Tokens(s string) int {
	n := 0
	prev := 0 // 0 whitespace or start, 1 name, 2 symbol
	for _, r := range s {
		cur := 2
		switch {
		case unicode.IsSpace(r):
			cur = 0
		case nameChar(r):
			cur = 1
		}
		if cur != 0 && cur != prev {
			n++
		}
		prev = cur
	}
	return n
}

// Normalize drops every whitespace character.
func Normalize(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

// Literal is a literal of the body as literals.mjs lists it.
type Literal struct {
	Kind  string `json:"kind"` // string, template or regex
	Value string `json:"value"`
}

// Value is the text a literal stands for. A regular expression stands for
// its source without the flags, a leading ^ and a trailing unescaped $, and
// with escaped symbols unescaped (\. is "."); escapes of letters and digits
// (\d, \s) stay, since they stand for classes, not characters.
func Value(l Literal) string {
	if l.Kind != "regex" {
		return l.Value
	}
	src := l.Value[1:strings.LastIndex(l.Value, "/")]
	src = strings.TrimPrefix(src, "^")
	var b strings.Builder
	rs := []rune(src)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		if r == '\\' && i+1 < len(rs) {
			next := rs[i+1]
			if !unicode.IsLetter(next) && !unicode.IsDigit(next) {
				b.WriteRune(next)
			} else {
				b.WriteRune('\\')
				b.WriteRune(next)
			}
			i++
			continue
		}
		if r == '$' && i == len(rs)-1 {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Result is the detection at one stage end.
type Result struct {
	// Candidates are the distinct inputs with at least MinTokens tokens.
	Candidates int
	// Exact counts the candidates equal to a literal's value; Normalized
	// those equal after dropping whitespace from both (it includes Exact).
	Exact, Normalized int
	// Matched are the normalized matches in input order.
	Matched []string
}

// Match looks for each candidate input among the literals.
func Match(inputs []string, literals []Literal) Result {
	exact, norm := map[string]bool{}, map[string]bool{}
	for _, l := range literals {
		v := Value(l)
		exact[v] = true
		norm[Normalize(v)] = true
	}
	var r Result
	for _, in := range inputs {
		if Tokens(in) < MinTokens {
			continue
		}
		r.Candidates++
		if exact[in] {
			r.Exact++
		}
		if norm[Normalize(in)] {
			r.Normalized++
			r.Matched = append(r.Matched, in)
		}
	}
	return r
}

// InputsUpTo returns the distinct inputs of the counterexamples sent at
// stages up to k, in the order first sent. Counterexamples without an input
// (parse could not be called) have nothing to write into the body.
func InputsUpTo(sent []stageend.Sent, k int) []string {
	var out []string
	for _, s := range sent {
		in := s.Counterexample.Input
		if s.Stage > k || s.Counterexample.Outcome == protocol.Uncallable || in == "" || slices.Contains(out, in) {
			continue
		}
		out = append(out, in)
	}
	return out
}

// Row is the detection at one completed stage; Sent is the number of
// distinct inputs sent up to the stage.
type Row struct {
	Stage, Sent int
	Result
}

// FormatRows writes the rows as the TSV of cmd/overfit (overfit.tsv).
func FormatRows(rows []Row) string {
	var b strings.Builder
	b.WriteString("stage\tsent\tcandidates\texact\tnormalized\n")
	for _, r := range rows {
		fmt.Fprintf(&b, "%d\t%d\t%d\t%d\t%d\n", r.Stage, r.Sent, r.Candidates, r.Exact, r.Normalized)
	}
	return b.String()
}

// Dir is a stage-end copy and its body files.
type Dir struct {
	Path  string
	Files []string
}

// RunLiterals runs literals.mjs on each directory in one container of the
// agent image (Node and TypeScript of the harness, no network), and returns
// the literals of each directory's files.
func RunLiterals(image, script string, dirs []Dir) ([][]Literal, error) {
	tmp, err := os.MkdirTemp("", "overfit-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	args := []string{"run", "--rm", "--network", "none", "-v", script + ":/o/literals.mjs:ro", "-v", tmp + ":/o/m:ro",
		"-e", "TYPESCRIPT=/usr/local/lib/node_modules/typescript"}
	type entry struct {
		Dir   string   `json:"dir"`
		Files []string `json:"files"`
	}
	var manifest []entry
	for i, d := range dirs {
		abs, err := filepath.Abs(d.Path)
		if err != nil {
			return nil, err
		}
		mount := "/s/" + strconv.Itoa(i)
		args = append(args, "-v", abs+":"+mount+":ro")
		manifest = append(manifest, entry{Dir: mount, Files: append([]string{}, d.Files...)})
	}
	b, err := json.Marshal(manifest)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(tmp, "manifest.json"), b, 0o644); err != nil {
		return nil, err
	}
	args = append(args, "--entrypoint", "node", image, "/o/literals.mjs", "/o/m/manifest.json")
	cmd := exec.Command("docker", args...)
	cmd.Env = append(os.Environ(), "PATH="+os.Getenv("HOME")+"/.docker/bin:"+os.Getenv("PATH"))
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("overfit: literals: %w: %s", err, errb.String())
	}
	var result [][]Literal
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 1<<20), 1<<28)
	for sc.Scan() {
		var line struct {
			Literals []Literal `json:"literals"`
		}
		if err := json.Unmarshal(sc.Bytes(), &line); err != nil {
			return nil, err
		}
		result = append(result, line.Literals)
	}
	if len(result) != len(dirs) {
		return nil, fmt.Errorf("overfit: want %d results, got %d: %s", len(dirs), len(result), errb.String())
	}
	return result, sc.Err()
}
