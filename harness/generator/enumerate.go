package generator

// rejected aborts one enumerated choice sequence where random generation
// would draw again.
type rejected struct{}

// Enumerate calls visit with every tree the generator can produce at stage k
// for a target size and depth, using minimal identifiers and literals. It
// walks every sequence of choices depth first; a sequence that would make the
// generator draw again is skipped, since random generation would continue
// with another sequence.
func Enumerate(k, size, depth int, visit func(*Node)) {
	enumerate(k, size, depth, nil, visit)
}

// enumerate is Enumerate with identifiers drawn from identifiers, or fixed to
// "a" when it is nil.
func enumerate(k, size, depth int, identifiers []string, visit func(*Node)) {
	var prefix []int
	for {
		var choices, counts []int
		g := generation{
			intN: func(n int) int {
				i := len(choices)
				c := 0
				if i < len(prefix) {
					c = prefix[i]
				}
				choices, counts = append(choices, c), append(counts, n)
				return c
			},
			retry:        func() { panic(rejected{}) },
			minimalTexts: true,
			identifiers:  identifiers,
			stage:        k,
		}
		if n, ok := enumerateOne(&g, size, depth); ok {
			visit(n)
		}
		// Advance to the next sequence: increment the last choice that has
		// alternatives left, dropping the choices after it.
		i := len(choices) - 1
		for i >= 0 && choices[i]+1 >= counts[i] {
			i--
		}
		if i < 0 {
			return
		}
		prefix = append(choices[:i:i], choices[i]+1)
	}
}

func enumerateOne(g *generation, size, depth int) (n *Node, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, isReject := r.(rejected); !isReject {
				panic(r)
			}
			n, ok = nil, false
		}
	}()
	return g.tree(size, depth), true
}
