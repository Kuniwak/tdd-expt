package cost

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Model is the price table of a subject model (formal-plan.md 2.7, G48):
// the prices of a call, and for a model priced by the length of the
// prompt, the higher prices of a call whose prompt is over LongOver tokens.
type Model struct {
	Prices   Prices
	Long     Prices
	LongOver int64 // 0: one price for every call
}

// The list prices of the extra experiment's models at its start
// (2026-11-26, USD per million tokens, platform.claude.com pricing page).
var (
	Sonnet55 = Prices{Input: 2, Output: 10, CacheRead: 0.1, CacheWrite5m: 2.5, CacheWrite1h: 4}
	// Haiku55 is the card of a call whose prompt is 100,000 tokens or
	// fewer, and Haiku55Long of a longer one.
	Haiku55     = Prices{Input: 0.1, Output: 0.5, CacheRead: 0.01, CacheWrite5m: 0.125, CacheWrite1h: 0.2}
	Haiku55Long = Prices{Input: 0.5, Output: 2.5, CacheRead: 0.05, CacheWrite5m: 0.625, CacheWrite1h: 1}
)

var models = map[string]Model{
	DefaultModel:        {Prices: Opus55},
	"claude-sonnet-5-5": {Prices: Sonnet55},
	"claude-haiku-5-5":  {Prices: Haiku55, Long: Haiku55Long, LongOver: 100_000},
}

// ModelPrices returns the price table of a subject model.
func ModelPrices(id string) (Model, error) {
	m, ok := models[id]
	if !ok {
		return Model{}, fmt.Errorf("no price table for model %q", id)
	}
	return m, nil
}

// Tiered reports whether a call's price depends on the length of its
// prompt, so that only the calls one by one, not a turn's sum, can be
// priced.
func (m Model) Tiered() bool { return m.LongOver > 0 }

// CallCost returns the token cost of one API call.
func (m Model) CallCost(t Tokens) float64 { return t.Cost(m.CallPrices(t)) }

// CallPrices returns the card one API call is priced at. The prompt is
// every input token of the call, cache reads and writes included.
func (m Model) CallPrices(t Tokens) Prices {
	if m.Tiered() && t.Input+t.CacheRead+t.CacheWrite5m+t.CacheWrite1h > m.LongOver {
		return m.Long
	}
	return m.Prices
}

// ModelFile is the file of a trial record that names its subject model.
// A record without it, such as one of the main experiment, ran Opus 5.5.
const ModelFile = "model.txt"

// DefaultModel is the subject model of the main experiment (formal-plan.md
// 1.4).
const DefaultModel = "claude-opus-5-5"

// RecordModel returns the subject model of a trial record.
func RecordModel(rec string) (string, error) {
	b, err := os.ReadFile(filepath.Join(rec, ModelFile))
	if errors.Is(err, fs.ErrNotExist) {
		return DefaultModel, nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}
