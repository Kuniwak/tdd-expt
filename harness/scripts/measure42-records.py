#!/usr/bin/env python3
"""Reads the records of the stage-42 measurement (docs/stage42-measurement-plan.md)
and prints only values that do not tell the two trials apart.

Usage:
  measure42-records.py usage <runs dir>    # the rise of the seven-day window
  measure42-records.py report <runs dir>   # the pooled report of section 6

<runs dir> holds S1/attempt<N> and S2/attempt<N> (runs/measure42).

usage prints the rise of rate_limit_info.unifiedWindows.seven_day.utilization
over the rate-limit events of every attempt of both trials, summed over the
windows (a reset starts a new window), or "unknown" when there is none. It
is a value of the account, so it includes anything else the account used
meanwhile, and it misses the use before the first event of each window.

report reads the accepted attempts (done.txt) in a random order and prints
sums, values in order of size, and counts over both trials; it never prints
a value with the name of its trial. The form was fixed with synthetic records
before the real ones (section 6). Run with python3 -I.
"""
import glob
import json
import os
import random
import sys

STAGE = 42
LIMIT = 20  # protocol.ModeCounterexamples
ACCEPT, REJECT = 1, 2  # requirement.Accept, requirement.Reject
ACCEPTED, REJECTED, TIMED_OUT, UNCALLABLE = 0, 1, 2, 3  # scorer.Outcome and protocol.Outcome
COMPLETED = 0  # trial.Completed


def usage(runs):
    lo, hi = {}, {}
    for path in glob.glob(os.path.join(runs, "S*", "attempt*", "transcript.jsonl")):
        with open(path, encoding="utf-8", errors="replace") as f:
            for line in f:
                try:
                    e = json.loads(line)
                    w = e["rate_limit_info"]["unifiedWindows"]["seven_day"] if e.get("type") == "rate_limit_event" else None
                    u, r = float(w["utilization"]), w["resetsAt"]
                except (ValueError, KeyError, TypeError, AttributeError):
                    continue
                lo[r] = min(lo.get(r, u), u)
                hi[r] = max(hi.get(r, u), u)
    if not lo:
        return None
    return sum(hi[r] - lo[r] for r in lo)


def correct(want, got):
    if want == ACCEPT:
        return got == ACCEPTED
    if want == REJECT:
        return got == REJECTED
    return True


def counterexamples(result):
    first = (result or {}).get("Counterexample")
    if not first:
        return []
    return [first] + list(result.get("More") or [])


def read_trial(d):
    """The stage-42 values of one accepted attempt."""
    with open(os.path.join(d, "summary.json")) as f:
        s = json.load(f)["summary"]
    t = {
        "passed": s["Outcome"] == COMPLETED and s["Stage"] == STAGE,
        "send_backs": (s.get("SendBacks") or {}).get(str(STAGE), 0),
        "tok": (s.get("PerStage") or {}).get(str(STAGE), {}).get("Tok", 0.0),
        "time": (s.get("PerStage") or {}).get(str(STAGE), {}).get("Time", 0) / 1e9,
        "wrong": [],  # (scoring number from 1, wrong inputs) of each sample scoring
        "rechecks": 0, "sent": 0, "timeouts": 0, "uncallable": 0,
    }
    for path in sorted(glob.glob(os.path.join(d, "scoring", "%02d-*" % STAGE, "score.json"))):
        n = int(os.path.basename(os.path.dirname(path)).split("-")[1]) + 1
        with open(path) as f:
            sc = json.load(f)
        ces = counterexamples(sc.get("result"))
        t["sent"] += len(ces)
        t["timeouts"] += sum(1 for c in ces if c.get("Outcome") == TIMED_OUT)
        t["uncallable"] += sum(1 for c in ces if c.get("Outcome") == UNCALLABLE)
        if sc.get("recheck"):
            t["rechecks"] += 1
            continue
        wrong = sum(1 for r in sc.get("records") or [] if not correct(r["Case"]["Want"], r["Result"]["Outcome"]))
        t["wrong"].append((n, wrong))
    return t


def accepted(runs):
    path = os.path.join(runs, "done.txt")
    if not os.path.exists(path):
        return []
    with open(path) as f:
        return [os.path.join(runs, *line.split()) for line in f if line.strip()]


def missing(runs):
    path = os.path.join(runs, "missing.txt")
    if not os.path.exists(path):
        return 0
    with open(path) as f:
        return sum(1 for line in f if line.strip())


def report(runs):
    dirs = accepted(runs)
    random.SystemRandom().shuffle(dirs)
    trials = [read_trial(d) for d in dirs]
    out = []
    out.append("trials accepted: %d (missing: %d)" % (len(trials), missing(runs)))
    passed = sum(1 for t in trials if t["passed"])
    out.append("passed stage %d: %d" % (STAGE, passed))
    out.append("truncated at stage %d: %d" % (STAGE, len(trials) - passed))
    out.append("stopped by the usage stop: %s" % ("yes" if os.path.exists(os.path.join(runs, "stop")) else "no"))
    sb = sorted(t["send_backs"] for t in trials)
    out.append("send-backs at stage %d: sum %d, in order %s" % (STAGE, sum(sb), " ".join(map(str, sb))))
    out.append("token cost at stage %d (USD, both trials): %.2f" % (STAGE, sum(t["tok"] for t in trials)))
    out.append("time cost at stage %d (seconds, both trials): %.0f" % (STAGE, sum(t["time"] for t in trials)))
    out.append("sample scorings: %d; rechecks: %d" % (sum(len(t["wrong"]) for t in trials), sum(t["rechecks"] for t in trials)))
    out.append("counterexamples sent: %d (timeouts %d, uncallable %d)" % (
        sum(t["sent"] for t in trials), sum(t["timeouts"] for t in trials), sum(t["uncallable"] for t in trials)))
    over = sum(1 for t in trials for _, w in t["wrong"] if w > LIMIT)
    # The later half of a trial's sample scorings: position i (from 0) of m
    # with 2i >= m.
    late = sum(1 for t in trials if any(w > LIMIT for i, (_, w) in enumerate(t["wrong"]) if 2 * i >= len(t["wrong"])))
    out.append("sample scorings with more than %d wrong inputs: %d; trials with one in the later half: %d" % (LIMIT, over, late))
    out.append("wrong inputs per sample scoring, both trials, by scoring number:")
    bins = {}
    for t in trials:
        for n, w in t["wrong"]:
            bins.setdefault((n - 1) // 10, []).append(w)
    for b in sorted(bins):
        ws = bins[b]
        out.append("  %d-%d: mean %.1f max %d (%d scorings)" % (10 * b + 1, 10 * b + 10, sum(ws) / len(ws), max(ws), len(ws)))
    u = usage(runs)
    out.append("seven-day window used (both trials and anything else on the account): %s" % ("unknown" if u is None else "%.3f" % u))
    return "\n".join(out) + "\n"


def main(argv):
    if len(argv) != 3 or argv[1] not in ("usage", "report"):
        print(__doc__, file=sys.stderr)
        return 2
    if argv[1] == "usage":
        u = usage(argv[2])
        print("unknown" if u is None else "%.3f" % u)
        return 0
    sys.stdout.write(report(argv[2]))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
