package sample

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"

	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/oracle"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/stage"
)

// Key identifies a sample: the pair, the stage, and the count of scorings at
// that stage so far (formal-plan.md 1.5, seeds).
type Key struct {
	Pair  uint64
	Stage int
	N     int
}

// Rand returns the random source of the sample, the same for both trials of
// the pair.
func (k Key) Rand() *rand.Rand {
	return rand.New(rand.NewPCG(Seed(k)))
}

// PickRand returns the random source that chooses which wrong input of the
// sample to shrink (formal-plan.md 1.6). It is derived from the same key as
// the sample but labelled apart, so its draws never shift the sample's.
func (k Key) PickRand() *rand.Rand {
	return rand.New(rand.NewPCG(fnv1a(fmt.Sprintf("pick/%d/%d/%d", k.Pair, k.Stage, k.N)), k.Pair))
}

// Seed derives the seed of the sample from its key.
func Seed(k Key) (uint64, uint64) {
	return fnv1a(fmt.Sprintf("%d/%d/%d", k.Pair, k.Stage, k.N)), k.Pair
}

// fnv1a hashes s with 64-bit FNV-1a.
func fnv1a(s string) uint64 {
	h := uint64(14695981039346656037)
	for _, b := range []byte(s) {
		h ^= uint64(b)
		h *= 1099511628211
	}
	return h
}

// Stored is a drawn sample with its report.
type Stored struct {
	// Generator is the generator.Version the sample was drawn with.
	Generator string
	Scope     protocol.Scope
	// Plan names the cut of the plan a sample of the mode or deletion stage
	// was drawn in, empty for the full plan; the samples of the syntax
	// stages are the same in every plan and leave it empty.
	Plan   string `json:",omitempty"`
	Cases  []Case
	Report Report
}

// Store keeps samples drawn in advance in a directory. Drawing is
// deterministic given the key and the oracles, so a stored sample is the
// sample Draw would return; the store only saves the work (memoization).
type Store struct {
	Dir string
	// Plan is the plan of stages the samples are drawn in; the zero value
	// is stage.Full.
	Plan stage.Plan
}

func (s Store) path(k Key) string {
	return filepath.Join(s.Dir, fmt.Sprintf("pair%d", k.Pair), fmt.Sprintf("%02d-%03d.json", k.Stage, k.N))
}

// planLabel is Stored.Plan of a sample of the key drawn in the store's plan.
func (s Store) planLabel(k Key) string {
	if k.Stage < stage.Mode || s.Plan == stage.Full {
		return ""
	}
	return s.Plan.Cut().String()
}

// Load returns the stored sample of the key, or ok false if none is stored,
// or if the sample of the mode or deletion stage was drawn in another plan.
func (s Store) Load(k Key) (Stored, bool, error) {
	b, err := os.ReadFile(s.path(k))
	if errors.Is(err, fs.ErrNotExist) {
		return Stored{}, false, nil
	}
	if err != nil {
		return Stored{}, false, err
	}
	var st Stored
	if err := json.Unmarshal(b, &st); err != nil {
		return Stored{}, false, fmt.Errorf("sample: stored %s: %w", s.path(k), err)
	}
	if st.Generator != generator.Version {
		return Stored{}, false, fmt.Errorf("sample: %s was drawn with generator %q, not %q; draw the samples again", s.path(k), st.Generator, generator.Version)
	}
	if st.Plan != s.planLabel(k) {
		return Stored{}, false, nil
	}
	return st, true, nil
}

// Save stores a sample, drawn in the store's plan.
func (s Store) Save(k Key, st Stored) error {
	st.Plan = s.planLabel(k)
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path(k)), 0o755); err != nil {
		return err
	}
	return os.WriteFile(s.path(k), b, 0o644)
}

// Get returns the stored sample of the key for the scope, drawing it if it is
// not stored (or stored for another scope).
func (s Store) Get(k Key, scope protocol.Scope, asks oracle.Asks) (Stored, error) {
	st, ok, err := s.Load(k)
	if err != nil {
		return Stored{}, err
	}
	if ok && st.Scope == scope {
		return st, nil
	}
	cases, rep, err := DrawIn(s.Plan, k.Rand(), k.Stage, scope, asks)
	if err != nil {
		return Stored{}, err
	}
	return Stored{Generator: generator.Version, Scope: scope, Plan: s.planLabel(k), Cases: cases, Report: rep}, nil
}
