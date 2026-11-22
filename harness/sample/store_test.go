package sample_test

import (
	"encoding/json"
	"testing"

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
	if err := store.Save(key, sample.Stored{Scope: protocol.PerTurn, Cases: live, Report: rep}); err != nil {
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
