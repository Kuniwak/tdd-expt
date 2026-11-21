package generator

import (
	_ "embed"
	"encoding/csv"
	"fmt"
	"math/rand/v2"
	"sort"
	"strconv"
	"strings"
)

//go:embed distribution/distribution.tsv
var distributionTSV string

// Shape is a (depth, size) pair of appendix C.
type Shape struct {
	Depth int
	Size  int
}

// Distribution is the joint distribution of shapes (formal-plan.md appendix C).
type Distribution struct {
	shapes     []Shape
	cumulative []float64
}

// AppendixC is the distribution of appendix C.
var AppendixC = MustParseDistribution(distributionTSV)

// MustParseDistribution parses a TSV with columns depth, size, weight.
func MustParseDistribution(tsv string) Distribution {
	r := csv.NewReader(strings.NewReader(tsv))
	r.Comma = '\t'
	records, err := r.ReadAll()
	if err != nil {
		panic(err)
	}
	if len(records) < 2 || strings.Join(records[0], ",") != "depth,size,weight" {
		panic("generator: distribution needs the header depth, size, weight and at least one row")
	}
	var d Distribution
	total := 0.0
	for _, rec := range records[1:] {
		depth, err1 := strconv.Atoi(rec[0])
		size, err2 := strconv.Atoi(rec[1])
		w, err3 := strconv.ParseFloat(rec[2], 64)
		if err1 != nil || err2 != nil || err3 != nil || w <= 0 {
			panic(fmt.Sprintf("generator: malformed distribution row %v", rec))
		}
		total += w
		d.shapes = append(d.shapes, Shape{Depth: depth, Size: size})
		d.cumulative = append(d.cumulative, total)
	}
	for i := range d.cumulative {
		d.cumulative[i] /= total
	}
	return d
}

// Draw draws a shape.
func (d Distribution) Draw(rng *rand.Rand) Shape {
	u := rng.Float64()
	i := sort.SearchFloat64s(d.cumulative, u)
	return d.shapes[min(i, len(d.shapes)-1)]
}

// MaxDepth returns the largest depth of the distribution.
func (d Distribution) MaxDepth() int {
	m := 0
	for _, s := range d.shapes {
		m = max(m, s.Depth)
	}
	return m
}
