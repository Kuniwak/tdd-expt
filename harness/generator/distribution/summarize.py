"""Turns the output of measure.cjs into the joint distribution of (depth, size)
used by the generator (formal-plan.md appendix C). Each of the six sources
(five fixtures of jsdoctypeparser and jsduck) gets the same total weight, so
that DefinitelyTyped, which has about 98% of the unique expressions, does not
decide the distribution alone.

Usage: python3 -I summarize.py measure.tsv > distribution.tsv
Output TSV: depth, size, weight (weights sum to 1).
"""
import collections
import csv
import sys

rows = list(csv.DictReader(open(sys.argv[1], newline=''), delimiter='\t', quoting=csv.QUOTE_NONE))
by_source = collections.defaultdict(list)
for r in rows:
    by_source[r['source']].append((int(r['depth']), int(r['size'])))
weights = collections.Counter()
for pairs in by_source.values():
    for p in pairs:
        weights[p] += 1 / (len(by_source) * len(pairs))
w = csv.writer(sys.stdout, delimiter='\t', lineterminator='\n')
w.writerow(['depth', 'size', 'weight'])
for (d, s), x in sorted(weights.items()):
    w.writerow([d, s, f'{x:.12g}'])
