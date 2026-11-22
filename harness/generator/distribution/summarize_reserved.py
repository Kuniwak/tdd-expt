"""Turns the output of reserved.cjs into the probability that the generator
draws each reserved word as an identifier (assumptions-goal2.md G46). A word's
probability is its share of the names in a source, averaged over the sources
with the same weight each (as summarize.py does for appendix C), pooling the
name positions. Words that never appear as names are left out: the generator
does not draw them.

Usage: python3 -I summarize_reserved.py reserved.measure.tsv > reserved.tsv
Output TSV: word, weight.
"""
import collections
import csv
import sys

rows = list(csv.DictReader(open(sys.argv[1], newline=''), delimiter='\t', quoting=csv.QUOTE_NONE))
names = collections.Counter()
words = collections.defaultdict(collections.Counter)
for r in rows:
    if r['word'] == '*':
        names[r['source']] += int(r['count'])
    else:
        words[r['word']][r['source']] += int(r['count'])
w = csv.writer(sys.stdout, delimiter='\t', lineterminator='\n')
w.writerow(['word', 'weight'])
for word in sorted(words):
    x = sum(words[word][s] / names[s] for s in names) / len(names)
    w.writerow([word, f'{x:.12g}'])
