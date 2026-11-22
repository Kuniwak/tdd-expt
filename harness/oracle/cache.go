package oracle

import (
	"sync"

	"github.com/Kuniwak/tdd-expt/harness/requirement"
)

// Cache remembers the verdicts of the four oracles by input. The oracles are
// pure functions of the input, so a cached verdict is the verdict asking
// again would give.
type Cache struct {
	mu       sync.Mutex
	verdicts map[string]requirement.Verdicts
	hits     int
	misses   int
}

// CacheStats counts the answers from the cache and the questions to the oracles.
type CacheStats struct {
	Hits    int
	Misses  int
	Entries int
}

// Stats returns the counts so far.
func (c *Cache) Stats() CacheStats {
	c.mu.Lock()
	defer c.mu.Unlock()
	return CacheStats{Hits: c.hits, Misses: c.misses, Entries: len(c.verdicts)}
}

// NewCache returns an empty cache.
func NewCache() *Cache {
	return &Cache{verdicts: map[string]requirement.Verdicts{}}
}

// Put records the verdicts of an input.
func (c *Cache) Put(input string, v requirement.Verdicts) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.verdicts[input] = v
}

// Judge returns a judge that answers from the cache and asks the oracles only
// for inputs it has not seen.
func (c *Cache) Judge(asks Asks) func(string) (requirement.Verdicts, error) {
	return func(input string) (requirement.Verdicts, error) {
		c.mu.Lock()
		v, ok := c.verdicts[input]
		if ok {
			c.hits++
		} else {
			c.misses++
		}
		c.mu.Unlock()
		if ok {
			return v, nil
		}
		v, err := asks.Judge(input)
		if err != nil {
			return v, err
		}
		c.Put(input, v)
		return v, nil
	}
}
