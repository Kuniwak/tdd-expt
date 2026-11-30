package oracle

// Starter starts the oracle servers and returns their asks and what closes
// them.
type Starter func() (Asks, func() error, error)

// Restarting holds oracle servers that are started afresh before the next
// question once one of them failed: a client of a failed server stays
// broken, and a measurement that leaves out only the input the oracles
// failed on (DR-128, DR-141) must ask the inputs after it of fresh servers.
type Restarting struct {
	start    Starter
	asks     Asks
	closeAll func() error
	broken   bool
}

// NewRestarting starts the servers.
func NewRestarting(start Starter) (*Restarting, error) {
	asks, closeAll, err := start()
	if err != nil {
		return nil, err
	}
	return &Restarting{start: start, asks: asks, closeAll: closeAll}, nil
}

// Asks returns the asks of the servers, restarted after a failure.
func (r *Restarting) Asks() Asks {
	var out Asks
	for d := range out {
		out[d] = func(in string) (bool, error) {
			if r.broken {
				_ = r.closeAll()
				asks, closeAll, err := r.start()
				if err != nil {
					return false, err
				}
				r.asks, r.closeAll, r.broken = asks, closeAll, false
			}
			ok, err := r.asks[d](in)
			if err != nil {
				r.broken = true
			}
			return ok, err
		}
	}
	return out
}

// Close closes the servers.
func (r *Restarting) Close() error { return r.closeAll() }
