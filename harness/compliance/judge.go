package compliance

// Evaluation is the result of calling parse on the inputs of a stage at one
// snapshot.
type Evaluation struct {
	// Callable is false when the module could not be loaded. A call that
	// times out or ends the worker only leaves its input out of Agreed
	// (assumption G39).
	Callable bool
	// Agreed holds the keys of the inputs on which parse agreed with the
	// requirement.
	Agreed map[string]bool
}

// Judge classifies every event of a trial record (formal-plan.md 1.12,
// DR-097 to DR-100). inputs[i] holds the keys of S of events[i]; eval calls
// parse at a snapshot on the inputs of a stage. The baseline of an event is
// the last callable snapshot before it; the snapshots after it are those of
// its turn and later turns at its stage.
func Judge(turns []Turn, ordered []Snapshot, events []Event, inputs [][]string, testChange map[string]bool, eval func(Snapshot, int) (Evaluation, error)) ([]Judgment, error) {
	var classes []Judgment
	for i, e := range events {
		if len(inputs[i]) == 0 {
			classes = append(classes, Judgment{Class: NoImplementation})
			continue
		}
		baseline := map[string]bool{}
		for j := len(ordered) - 1; j >= 0; j-- {
			if ordered[j].Turn >= e.Turn {
				continue
			}
			ev, err := eval(ordered[j], e.Stage)
			if err != nil {
				return nil, err
			}
			if ev.Callable {
				baseline = restrict(ev.Agreed, inputs[i])
				break
			}
		}
		var after []Observed
		for _, s := range After(turns, ordered, e) {
			ev, err := eval(s, e.Stage)
			if err != nil {
				return nil, err
			}
			after = append(after, Observed{TestChange: testChange[s.Commit], Callable: ev.Callable, Agreed: restrict(ev.Agreed, inputs[i])})
		}
		classes = append(classes, ClassifyEvent(baseline, after))
	}
	return classes, nil
}

// After returns the snapshots after event e, up to the end of its stage, in
// order: those of its turn and the later turns at its stage, where the
// implementation point is looked for (formal-plan.md 1.12).
func After(turns []Turn, ordered []Snapshot, e Event) []Snapshot {
	var out []Snapshot
	for _, s := range ordered {
		if s.Turn >= e.Turn && turns[s.Turn].Stage == e.Stage {
			out = append(out, s)
		}
	}
	return out
}

// restrict keeps the agreed inputs that are in S of one event.
func restrict(agreed map[string]bool, in []string) map[string]bool {
	out := map[string]bool{}
	for _, k := range in {
		if agreed[k] {
			out[k] = true
		}
	}
	return out
}
