package generator

import (
	"bufio"
	"cmp"
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/Kuniwak/tdd-expt/harness/requirement"
)

// FindAmbiguitiesOnDisk returns what FindAmbiguities returns without keeping
// every string in memory, for sizes whose strings do not fit (assumption A7,
// size 6). It writes a fingerprint of each derivation to bucket files in
// dir, finds the fingerprints that carry more than one use set, and then
// enumerates again keeping only the strings with those fingerprints.
func FindAmbiguitiesOnDisk(k, maxSize int, dir string) ([]Ambiguity, error) {
	return findAmbiguitiesOnDisk(derivations(k, maxSize), dir, 256, fingerprint)
}

func fingerprint(s string) uint64 {
	h := fnv.New64a()
	io.WriteString(h, s)
	return h.Sum64()
}

// useMask encodes a use set exactly; elements are stage numbers below 64.
func useMask(u []requirement.Element) uint64 {
	var m uint64
	for _, e := range u {
		if e < 0 || e >= 64 {
			panic(fmt.Sprintf("generator: element %d does not fit a use mask", e))
		}
		m |= 1 << e
	}
	return m
}

type record struct{ hash, use uint64 }

func findAmbiguitiesOnDisk(each func(visit func(string, []requirement.Element)), dir string, buckets int, hash func(string) uint64) ([]Ambiguity, error) {
	paths := make([]string, buckets)
	files := make([]*os.File, buckets)
	writers := make([]*bufio.Writer, buckets)
	for i := range buckets {
		paths[i] = filepath.Join(dir, fmt.Sprintf("bucket-%03d", i))
		f, err := os.Create(paths[i])
		if err != nil {
			return nil, err
		}
		defer os.Remove(paths[i])
		defer f.Close()
		files[i], writers[i] = f, bufio.NewWriterSize(f, 1<<16)
	}
	var werr error
	var buf [16]byte
	each(func(in string, u []requirement.Element) {
		if werr != nil {
			return
		}
		h := hash(in)
		binary.LittleEndian.PutUint64(buf[:8], h)
		binary.LittleEndian.PutUint64(buf[8:], useMask(u))
		_, werr = writers[h%uint64(buckets)].Write(buf[:])
	})
	if werr != nil {
		return nil, werr
	}
	candidates := map[uint64]bool{}
	for i := range buckets {
		if err := writers[i].Flush(); err != nil {
			return nil, err
		}
		if err := files[i].Close(); err != nil {
			return nil, err
		}
		if err := markCandidates(paths[i], candidates); err != nil {
			return nil, err
		}
		os.Remove(paths[i])
	}
	if len(candidates) == 0 {
		return nil, nil
	}
	return collectAmbiguities(each, func(in string) bool { return candidates[hash(in)] }), nil
}

// markCandidates adds to candidates every fingerprint of the bucket file that
// appears with more than one use mask.
func markCandidates(path string, candidates map[uint64]bool) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	rs := make([]record, len(b)/16)
	for i := range rs {
		rs[i] = record{binary.LittleEndian.Uint64(b[16*i:]), binary.LittleEndian.Uint64(b[16*i+8:])}
	}
	slices.SortFunc(rs, func(a, b record) int {
		return cmp.Or(cmp.Compare(a.hash, b.hash), cmp.Compare(a.use, b.use))
	})
	for i := 1; i < len(rs); i++ {
		if rs[i].hash == rs[i-1].hash && rs[i].use != rs[i-1].use {
			candidates[rs[i].hash] = true
		}
	}
	return nil
}
