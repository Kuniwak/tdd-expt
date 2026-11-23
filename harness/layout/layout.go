// Package layout finds the trial records of an attempt directory of a runs
// directory (runs/pair<N>/attempt<M>), so that the tools after the trials
// do not build the record paths from the group labels themselves.
package layout

import "path/filepath"

// Trial is a trial record and the group it was assigned to.
type Trial struct {
	Group, Dir string
}

// Groups returns both trial records of an attempt directory with their
// groups, T first. Only the analysis and the gate read the groups; the other
// tools use Records.
func Groups(attempt string) ([]Trial, error) {
	return []Trial{{"T", filepath.Join(attempt, "T")}, {"C", filepath.Join(attempt, "C")}}, nil
}

// Records returns both trial records of an attempt directory, without their
// groups.
func Records(attempt string) ([]string, error) {
	ts, err := Groups(attempt)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.Dir
	}
	return out, nil
}

// Attempt is the attempt directory of an accepted pair.
func Attempt(runs, pair, attempt string) string {
	return filepath.Join(runs, "pair"+pair, attempt)
}
