// Command overfit detects counterexamples written into the body (DR-106
// metric 3, quantitative part; assumption G64): at every completed stage of
// trial records, whether the inputs sent as counterexamples up to the stage
// appear as literals of the body (G1). It writes overfit.tsv (counts per
// stage) and overfit-matches.tsv (the matched inputs) into each record.
// Usage: overfit -harness <dir> <record dir>...
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/blind"
	"github.com/Kuniwak/tdd-expt/harness/metrics"
	"github.com/Kuniwak/tdd-expt/harness/overfit"
	"github.com/Kuniwak/tdd-expt/harness/stageend"
)

func main() {
	harness := flag.String("harness", ".", "harness module directory")
	image := flag.String("image", "tdd-expt-agent:latest", "image with Node and TypeScript")
	flag.Parse()
	for _, rec := range flag.Args() {
		if err := record(*harness, *image, rec); err != nil {
			// Name the record by pair and attempt only (blinding, G42).
			fmt.Fprintln(os.Stderr, blind.Error(rec, err))
			os.Exit(2)
		}
	}
}

func record(harness, image, rec string) error {
	static, err := filepath.Abs(filepath.Join(harness, "metrics", "static.mjs"))
	if err != nil {
		return err
	}
	script, err := filepath.Abs(filepath.Join(harness, "overfit", "literals.mjs"))
	if err != nil {
		return err
	}
	stages, dirs, err := metrics.StageEnds(rec)
	if err != nil {
		return err
	}
	sent, err := stageend.Counterexamples(rec)
	if err != nil {
		return err
	}
	statics, err := metrics.RunStatic(image, static, dirs)
	if err != nil {
		return err
	}
	var bodies []overfit.Dir
	for i := range stages {
		d := overfit.Dir{Path: dirs[i]}
		for _, f := range statics[i].Files {
			d.Files = append(d.Files, f.Path)
		}
		bodies = append(bodies, d)
	}
	lits, err := overfit.RunLiterals(image, script, bodies)
	if err != nil {
		return err
	}
	var rows []overfit.Row
	var matches strings.Builder
	matches.WriteString("stage\tinput\n")
	for i, k := range stages {
		inputs := overfit.InputsUpTo(sent, k)
		r := overfit.Match(inputs, lits[i])
		rows = append(rows, overfit.Row{Stage: k, Sent: len(inputs), Result: r})
		for _, m := range r.Matched {
			matches.WriteString(strconv.Itoa(k) + "\t" + strconv.Quote(m) + "\n")
		}
	}
	if err := os.WriteFile(filepath.Join(rec, "overfit.tsv"), []byte(overfit.FormatRows(rows)), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(rec, "overfit-matches.tsv"), []byte(matches.String()), 0o644)
}
