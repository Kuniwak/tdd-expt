#!/usr/bin/env python3
"""Test-first rates and tests at the last stage (review, items 7 and 10).

Usage: compliance_tests.py <runs dir of a model> <out dir>

Reads, for every trial of the accepted attempts (done.txt), compliance.json
(rho_plus, rho_minus, unjudgeable) and design.tsv (the test units of each
completed stage end; DR-098 test files, harness/metrics/tests.go), and
compliance/compliance-trials.tsv (TestLastShare, indicator 4 of 2.6).
Writes into <out dir>:
  trials-tests.tsv     per trial: pair, group, rho_plus, rho_minus,
                       last completed stage, test files / suites / cases there
  rho-summary.tsv      per group: min, quartiles, max of rho_plus and rho_minus
  tests-summary.tsv    per group: trials, trials with >= 1 test file and with
                       >= 1 test case at the last completed stage; the
                       distribution of TestLastShare
It does not open health.txt, *.out or summary.json.
"""
import csv, os, statistics, sys

runs, out = sys.argv[1], sys.argv[2]
os.makedirs(out, exist_ok=True)
accepted = {}
for line in open(os.path.join(runs, "done.txt")):
    f = line.split()
    if len(f) >= 3:
        accepted[f[0]] = f[2]

import json
rows = []
for pair, att in sorted(accepted.items()):
    adir = os.path.join(runs, "pair" + pair, att)
    for line in open(os.path.join(adir, "groups.tsv")):
        d, g = line.rstrip("\n").split("\t")[:2]
        rec = os.path.join(adir, d)
        c = json.load(open(os.path.join(rec, "compliance.json")))
        des = list(csv.DictReader(open(os.path.join(rec, "design.tsv")), delimiter="\t"))
        last = max(des, key=lambda r: int(r["stage"]))
        rows.append(dict(pair=pair, group=g, rho_plus=c["rho_plus"], rho_minus=c["rho_minus"], unjudgeable=c["unjudgeable"],
                         last_stage=int(last["stage"]), test_files=float(last["TestFiles"]),
                         test_suites=float(last["TestSuites"]), test_cases=float(last["TestCases"])))

with open(os.path.join(out, "trials-tests.tsv"), "w") as fh:
    keys = list(rows[0].keys())
    fh.write("\t".join(keys) + "\n")
    for r in rows:
        fh.write("\t".join(str(r[k]) for k in keys) + "\n")


def five(xs):
    xs = sorted(xs)
    q = statistics.quantiles(xs, n=4, method="inclusive")
    return [xs[0], q[0], q[1], q[2], xs[-1]]


with open(os.path.join(out, "rho-summary.tsv"), "w") as fh:
    fh.write("group\tmeasure\tn\tmin\tq1\tmedian\tq3\tmax\n")
    for g in ("T", "C"):
        for m in ("rho_plus", "rho_minus"):
            xs = [r[m] for r in rows if r["group"] == g and not r["unjudgeable"]]
            fh.write(f"{g}\t{m}\t{len(xs)}\t" + "\t".join(f"{v:.3f}" for v in five(xs)) + "\n")

tl = {"T": [], "C": []}
for r in csv.DictReader(open(os.path.join(runs, "compliance", "compliance-trials.tsv")), delimiter="\t"):
    if r["metric"] == "TestLastShare":
        for g in ("T", "C"):
            if r[g] != "NA":
                tl[g].append(float(r[g]))
with open(os.path.join(out, "tests-summary.tsv"), "w") as fh:
    fh.write("group\ttrials\twith_test_file\twith_test_case\tmedian_test_cases\ttestlast_n\ttestlast_mean\ttestlast_min\ttestlast_q1\ttestlast_median\ttestlast_q3\ttestlast_max\n")
    for g in ("T", "C"):
        rs = [r for r in rows if r["group"] == g]
        f5 = five(tl[g])
        fh.write(f"{g}\t{len(rs)}\t{sum(r['test_files'] > 0 for r in rs)}\t{sum(r['test_cases'] > 0 for r in rs)}\t"
                 f"{statistics.median(r['test_cases'] for r in rs)}\t{len(tl[g])}\t{statistics.mean(tl[g]):.3f}\t"
                 + "\t".join(f"{v:.3f}" for v in f5) + "\n")
