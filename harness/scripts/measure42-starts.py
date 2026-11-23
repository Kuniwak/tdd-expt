#!/usr/bin/env python3
"""Makes the starts of the stage-42 measurement (docs/stage42-measurement-plan.md)
from the calibration pair without showing which group each start came from.

For each trial of the pair, it takes the code at the end of stage 41 (the
subject of the last scoring at stage 41, which passed) and copies it to
<out>/S1 or <out>/S2. The trials are visited in a random order and the labels
are drawn at random; the group names are never printed or written.

Usage:
  measure42-starts.py check <attempt dir>        # print only whether both trials have a usable start
  measure42-starts.py make <attempt dir> <out>   # copy the starts to <out>/S1 and <out>/S2

<attempt dir> is runs/calibration/pair201/attempt1. <out> must not exist.
Run with python3 -I. Nothing here reads the trials' costs, transcripts, or
outcomes.
"""
import os
import random
import re
import shutil
import sys

LAST_SYNTAX = 41
SCORING = re.compile(r"^%02d-(\d{3})$" % LAST_SYNTAX)


def trials(attempt):
    """The trial directories of the attempt, in a random order."""
    names = [n for n in os.listdir(attempt) if os.path.isdir(os.path.join(attempt, n, "scoring"))]
    random.SystemRandom().shuffle(names)
    return [os.path.join(attempt, n) for n in names]


def last_subject(trial):
    """The subject of the last scoring at stage 41, or None."""
    scoring = os.path.join(trial, "scoring")
    ns = [int(m.group(1)) for m in map(SCORING.match, os.listdir(scoring)) if m]
    if not ns:
        return None
    return os.path.join(scoring, "%02d-%03d" % (LAST_SYNTAX, max(ns)), "subject")


def usable(subject):
    """A start the pilot b accepts: src/index.ts and no .git of its own."""
    return (subject is not None
            and os.path.isfile(os.path.join(subject, "src", "index.ts"))
            and not os.path.exists(os.path.join(subject, ".git")))


def main(argv):
    if len(argv) < 3 or argv[1] not in ("check", "make") or (argv[1] == "make") != (len(argv) == 4):
        print(__doc__, file=sys.stderr)
        return 2
    subjects = [last_subject(t) for t in trials(argv[2])]
    ok = len(subjects) == 2 and all(usable(s) for s in subjects)
    if argv[1] == "check":
        # One line for both trials together: no per-trial value is shown.
        print("both trials have a usable start" if ok else "not both trials have a usable start")
        return 0 if ok else 1
    if not ok:
        print("not both trials have a usable start", file=sys.stderr)
        return 1
    out = argv[3]
    os.makedirs(out)
    labels = ["S1", "S2"]
    random.SystemRandom().shuffle(labels)
    for label, subject in zip(labels, subjects):
        shutil.copytree(subject, os.path.join(out, label), ignore=shutil.ignore_patterns("node_modules", ".git"))
    print("wrote 2 starts")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
