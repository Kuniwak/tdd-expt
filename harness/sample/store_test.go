package sample_test

import (
	"encoding/json"
	"testing"

	"github.com/Kuniwak/tdd-expt/harness/generator"
	"github.com/Kuniwak/tdd-expt/harness/protocol"
	"github.com/Kuniwak/tdd-expt/harness/sample"
)

func TestStore_shouldReturnWhatDrawingReturns(t *testing.T) {
	// setup
	store := sample.Store{Dir: t.TempDir()}
	key := sample.Key{Pair: 3, Stage: 5, N: 2}
	live, rep, err := sample.Draw(key.Rand(), key.Stage, protocol.PerTurn, typoSensitive())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(key, sample.Stored{Generator: generator.Version, Scope: protocol.PerTurn, Cases: live, Report: rep}); err != nil {
		t.Fatal(err)
	}

	// execute
	stored, err := store.Get(key, protocol.PerTurn, typoSensitive())
	drawn, err2 := sample.Store{Dir: t.TempDir()}.Get(key, protocol.PerTurn, typoSensitive())

	// assert
	if err != nil || err2 != nil {
		t.Fatal(err, err2)
	}
	a, _ := json.Marshal(stored.Cases)
	b, _ := json.Marshal(drawn.Cases)
	if string(a) != string(b) {
		t.Error("the stored sample differs from the sample drawn again")
	}
}

func TestStore_shouldRefuseASampleOfAnotherGenerator(t *testing.T) {
	// setup
	store := sample.Store{Dir: t.TempDir()}
	key := sample.Key{Pair: 1, Stage: 1, N: 0}
	if err := store.Save(key, sample.Stored{Generator: "old", Scope: protocol.PerTurn}); err != nil {
		t.Fatal(err)
	}

	// execute
	_, _, err := store.Load(key)

	// assert
	if err == nil {
		t.Error("want an error, got none")
	}
}

func TestStore_Get_shouldRefuseASampleOfAnotherGenerator(t *testing.T) {
	// setup
	store := sample.Store{Dir: t.TempDir()}
	key := sample.Key{Pair: 1, Stage: 5, N: 0}
	if err := store.Save(key, sample.Stored{Generator: "old", Scope: protocol.PerTurn}); err != nil {
		t.Fatal(err)
	}

	// execute
	_, err := store.Get(key, protocol.PerTurn, typoSensitive())

	// assert
	if err == nil {
		t.Error("want an error, got none")
	}
}

func TestStore_Get_shouldUseTheStoredSampleOfTheScope(t *testing.T) {
	testCases := map[string]struct {
		scope protocol.Scope
		want  int
	}{
		"stored scope is returned without drawing": {scope: protocol.PerTurn, want: 1},
		"another scope is drawn":                   {scope: protocol.Milestone, want: 400},
	}

	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			// setup: a stored per-turn sample that drawing would not give
			store := sample.Store{Dir: t.TempDir()}
			key := sample.Key{Pair: 1, Stage: 5, N: 0}
			stored := sample.Stored{Generator: generator.Version, Scope: protocol.PerTurn, Cases: []sample.Case{{Input: "stored"}}}
			if err := store.Save(key, stored); err != nil {
				t.Fatal(err)
			}

			// execute
			got, err := store.Get(key, tc.scope, typoSensitive())

			// assert
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Cases) != tc.want || got.Scope != tc.scope {
				t.Errorf("want %d cases of scope %v, got %d of %v", tc.want, tc.scope, len(got.Cases), got.Scope)
			}
		})
	}
}

func TestKey_PickRand_shouldBeReproducibleAndIndependentOfTheSample(t *testing.T) {
	// setup
	key := sample.Key{Pair: 3, Stage: 5, N: 2}
	draw := func(r interface{ Uint64() uint64 }) [4]uint64 {
		return [4]uint64{r.Uint64(), r.Uint64(), r.Uint64(), r.Uint64()}
	}

	// execute
	pick := draw(key.PickRand())
	again := draw(key.PickRand())
	drawing := draw(key.Rand())
	otherPair := draw(sample.Key{Pair: 4, Stage: 5, N: 2}.PickRand())
	otherStage := draw(sample.Key{Pair: 3, Stage: 6, N: 2}.PickRand())
	otherN := draw(sample.Key{Pair: 3, Stage: 5, N: 3}.PickRand())

	// assert
	if pick != again {
		t.Errorf("the same key gave %v and %v", pick, again)
	}
	for name, other := range map[string][4]uint64{"the sample's source": drawing, "another pair": otherPair, "another stage": otherStage, "another count": otherN} {
		if pick == other {
			t.Errorf("the pick source equals %s: %v", name, pick)
		}
	}
}
