// Package stats provides the small statistical routines the harness needs.
package stats

// Mean returns the arithmetic mean of xs, which must not be empty.
func Mean(xs []float64) float64 {
	if len(xs) == 0 {
		panic("stats: Mean of an empty slice")
	}
	var s float64
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

// LeastSquares fits ys = intercept + slope * xs by ordinary least squares.
// xs and ys must have the same length, and xs must not all be equal.
func LeastSquares(xs, ys []float64) (intercept, slope float64) {
	if len(xs) != len(ys) {
		panic("stats: LeastSquares with slices of different lengths")
	}
	mx, my := Mean(xs), Mean(ys)
	var sxy, sxx float64
	for i := range xs {
		sxy += (xs[i] - mx) * (ys[i] - my)
		sxx += (xs[i] - mx) * (xs[i] - mx)
	}
	if sxx == 0 {
		panic("stats: LeastSquares with constant xs")
	}
	slope = sxy / sxx
	return my - slope*mx, slope
}
