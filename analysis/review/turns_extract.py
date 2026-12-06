#!/usr/bin/env python3
"""Exploratory extraction from turns.jsonl (review of the report, items 4 and 6).

Usage: turns_extract.py <runs dir of a model> <out dir>

Writes into <out dir>:
  cost-rawtok.tsv   cost.tsv of the model with the rows of metric "tok" only,
                    their cost replaced by the unpriced token count of the
                    stage (input + output + cache read + cache write 5m + 1h,
                    every model of the turn, subagents included); cens and the
                    other columns kept from cost.tsv. Only the accepted
                    attempts of done.txt, as cmd/dataset.
  rawtok-check.tsv  per trial: sum of tok in cost.tsv and of the turn costs
                    of turns.jsonl (a check that the stages line up)
  calls-tier.tsv    per group: API calls, those whose prompt (input + cache
                    read + cache write) is over 100,000 tokens, and the share
  incomplete.tsv    per turn that ended with an error (session.EndedWithError:
                    not completed, not interrupted, not stopped, not token
                    capped, no usage limit), over every attempt: pair, attempt,
                    group, stage, wall seconds, error kind; plus accepted flag
  waits.tsv         per group, accepted attempts and all attempts: number of
                    incomplete turns, their wall time, resend waits, and the
                    API retry time of the other turns (all excluded from the
                    time cost, formal-plan.md 1.9, 1.10)
It does not open health.txt, *.out or summary.json.
"""
import csv, glob, json, os, sys
from collections import defaultdict

runs, out = sys.argv[1], sys.argv[2]
os.makedirs(out, exist_ok=True)

accepted = {}
for line in open(os.path.join(runs, "done.txt")):
    f = line.split()
    if len(f) >= 3:
        accepted[f[0]] = f[2]


def groups(att):
    g = {}
    for line in open(os.path.join(att, "groups.tsv")):
        f = line.rstrip("\n").split("\t")
        if len(f) >= 2:
            g[f[0]] = f[1]
    return g


def turns(rec):
    p = os.path.join(rec, "turns.jsonl")
    if not os.path.exists(p):
        return
    with open(p) as fh:
        for line in fh:
            yield json.loads(line)


def raw(tokens):
    return sum(t.get("Input", 0) + t.get("Output", 0) + t.get("CacheRead", 0) + t.get("CacheWrite5m", 0) + t.get("CacheWrite1h", 0)
               for t in (tokens or {}).values())


def ended_with_error(t):
    return (not t.get("Completed") and not t.get("Interrupted") and not t.get("Stopped")
            and not t.get("TokenCapped") and t.get("LimitedUntil") is None)


rawtok = {}          # (trial id, stage) -> raw tokens
turncost = defaultdict(float)  # trial id -> sum of turn Cost.Tok
calls = defaultdict(lambda: [0, 0])
inc_rows = []
waits = defaultdict(lambda: defaultdict(float))
for att in sorted(glob.glob(os.path.join(runs, "pair*", "attempt*"))):
    if not os.path.isdir(att) or not os.path.exists(os.path.join(att, "groups.tsv")):
        continue
    pair = os.path.basename(os.path.dirname(att))[4:]
    name = os.path.basename(att)
    acc = accepted.get(pair) == name
    for d, g in groups(att).items():
        rec = os.path.join(att, d)
        tid = pair + "-" + g
        for e in turns(rec):
            t = e["Turn"]
            k = e["Stage"]
            for scope in (["all", "accepted"] if acc else ["all"]):
                w = waits[(scope, g)]
                w["resend_wait_s"] += (e.get("ResendWait") or 0) / 1e9
                if ended_with_error(t):
                    w["incomplete_turns"] += 1
                    w["incomplete_wall_s"] += (t.get("Wall") or 0) / 1e9
                else:
                    w["retry_wait_s"] += (t.get("RetryWait") or 0) / 1e9
                w["turns"] += 1
            if ended_with_error(t):
                inc_rows.append([pair, name, int(acc), g, k, (t.get("Wall") or 0) / 1e9, t.get("ResultSubtype") or "", t.get("Error") or "unknown"])
            if not acc:
                continue
            rawtok[(tid, k)] = rawtok.get((tid, k), 0) + raw(t.get("Tokens"))
            turncost[tid] += (e.get("Cost") or {}).get("Tok") or 0
            for c in t.get("Calls") or []:
                prompt = c.get("Input", 0) + c.get("CacheRead", 0) + c.get("CacheWrite5m", 0) + c.get("CacheWrite1h", 0)
                calls[g][0] += 1
                calls[g][1] += prompt > 100_000

cost = list(csv.DictReader(open(os.path.join(runs, "cost.tsv")), delimiter="\t"))
fields = list(cost[0].keys())
toksum = defaultdict(float)
with open(os.path.join(out, "cost-rawtok.tsv"), "w", newline="") as fh:
    w = csv.DictWriter(fh, fields, delimiter="\t", lineterminator="\n")
    w.writeheader()
    for r in cost:
        if r["metric"] != "tok":
            continue
        toksum[r["trial"]] += float(r["cost"])
        r = dict(r)
        key = (r["trial"], int(r["stage"]))
        if key not in rawtok:
            sys.exit("no turns for " + repr(key))
        r["cost"] = repr(float(rawtok[key]))
        w.writerow(r)

with open(os.path.join(out, "rawtok-check.tsv"), "w") as fh:
    fh.write("trial\ttok_cost_tsv\ttok_turns\n")
    for tid in sorted(toksum):
        fh.write(f"{tid}\t{toksum[tid]}\t{turncost[tid]}\n")

with open(os.path.join(out, "calls-tier.tsv"), "w") as fh:
    fh.write("group\tcalls\tover_100k\tshare\n")
    for g in sorted(calls):
        n, o = calls[g]
        fh.write(f"{g}\t{n}\t{o}\t{o / n if n else float('nan')}\n")

with open(os.path.join(out, "incomplete.tsv"), "w") as fh:
    fh.write("pair\tattempt\taccepted\tgroup\tstage\twall_s\tresult_subtype\terror\n")
    for r in inc_rows:
        fh.write("\t".join(str(x).replace("\t", " ").replace("\n", " ") for x in r) + "\n")

with open(os.path.join(out, "waits.tsv"), "w") as fh:
    fh.write("scope\tgroup\tturns\tincomplete_turns\tincomplete_wall_s\tresend_wait_s\tretry_wait_s\n")
    for (scope, g) in sorted(waits):
        w = waits[(scope, g)]
        fh.write(f"{scope}\t{g}\t{int(w['turns'])}\t{int(w['incomplete_turns'])}\t{w['incomplete_wall_s']:.1f}\t{w['resend_wait_s']:.1f}\t{w['retry_wait_s']:.1f}\n")
