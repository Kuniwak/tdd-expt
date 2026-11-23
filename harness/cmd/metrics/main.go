// Command metrics computes the design metrics (formal-plan.md 3.7, F1 to F4
// and F6; DR-102) at every completed stage of trial records and writes
// design.tsv into each, a column per field of metrics.Values.
// Usage: metrics -harness <dir> <record dir>...
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/Kuniwak/tdd-expt/harness/blind"
	"github.com/Kuniwak/tdd-expt/harness/metrics"
)

func main() {
	harness := flag.String("harness", ".", "harness module directory")
	image := flag.String("image", "tdd-expt-agent:latest", "image with Node and TypeScript")
	flag.Parse()
	script, err := filepath.Abs(filepath.Join(*harness, "metrics", "static.mjs"))
	if err != nil {
		panic(err)
	}
	if err := run(flag.Args(), *image, script); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

// run measures each record in turn and stops at the first error.
func run(recs []string, image, script string) error {
	for _, rec := range recs {
		if err := measure(rec, image, script); err != nil {
			return blind.Error(rec, err) // blinding, G42
		}
	}
	return nil
}

// measure writes design.tsv of one record.
func measure(rec, image, script string) error {
	rows, err := metrics.Trial(rec, image, script)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(rec, "design.tsv"), []byte(format(rows)), 0o644)
}

func format(rows []metrics.Row) string {
	var b strings.Builder
	t := reflect.TypeOf(metrics.Values{})
	b.WriteString("stage")
	for i := 0; i < t.NumField(); i++ {
		b.WriteString("\t" + t.Field(i).Name)
	}
	b.WriteString("\n")
	for _, r := range rows {
		fmt.Fprint(&b, r.Stage)
		v := reflect.ValueOf(r.Values)
		for i := 0; i < v.NumField(); i++ {
			x := v.Field(i).Float()
			if math.IsNaN(x) {
				b.WriteString("\tNA")
			} else {
				fmt.Fprintf(&b, "\t%g", x)
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}
