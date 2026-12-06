#!/usr/bin/env python3
"""Number of body files (G1) at the end of every completed stage (review, item 1).

Usage: body_files.py <runs dir of a model> <out tsv> [image]

For each trial of the accepted attempts (done.txt), takes the subject copy of
each completed stage's last scoring, as harness/metrics StageEnds does (G2),
and runs harness/metrics/static.mjs on it in the agent image (Node and
TypeScript of the harness, no network), as cmd/metrics does. Writes pair,
group, stage, files (the number of body files static.mjs reports: the code
files reachable from src/index.ts through relative imports).
It does not open health.txt, *.out or summary.json.
"""
import glob, json, os, re, subprocess, sys

runs, out = sys.argv[1], sys.argv[2]
image = sys.argv[3] if len(sys.argv) > 3 else "tdd-expt-agent:latest"
script = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", "..", "harness", "metrics", "static.mjs"))

accepted = {}
for line in open(os.path.join(runs, "done.txt")):
    f = line.split()
    if len(f) >= 3:
        accepted[f[0]] = f[2]


def stage_ends(rec):
    last = {}
    for name in os.listdir(os.path.join(rec, "scoring")):
        m = re.fullmatch(r"(\d+)-(\d+)", name)
        if not m or not os.path.isdir(os.path.join(rec, "scoring", name)):
            continue
        k, n = int(m.group(1)), int(m.group(2))
        if k not in last or n > last[k][0]:
            last[k] = (n, name)
    ends = []
    for k, (_, name) in sorted(last.items()):
        try:
            s = json.load(open(os.path.join(rec, "scoring", name, "score.json")))
        except (OSError, ValueError):
            continue
        ce = (s.get("result") or {}).get("Counterexample")
        if ce not in (None, [], {}):
            continue
        ends.append((k, name))
    return ends


count_js = ("let s='';process.stdin.on('data',c=>s+=c).on('end',()=>{try{const j=JSON.parse(s);"
            "console.log(j.error?'NA':j.files.length)}catch(e){console.log('NA')}})")
rows = []
for pair, att in sorted(accepted.items()):
    adir = os.path.join(runs, "pair" + pair, att)
    for line in open(os.path.join(adir, "groups.tsv")):
        d, g = line.rstrip("\n").split("\t")[:2]
        rec = os.path.abspath(os.path.join(adir, d))
        ends = stage_ends(rec)
        loop = "for d in " + " ".join("/s/" + n + "/subject" for _, n in ends) + \
               "; do node /m/static.mjs $d 2>/dev/null | node -e \"" + count_js + "\"; done"
        res = subprocess.run(["docker", "run", "--rm", "--network", "none", "-v", script + ":/m/static.mjs:ro",
                              "-e", "TYPESCRIPT=/usr/local/lib/node_modules/typescript", "-v", rec + "/scoring:/s:ro",
                              "--entrypoint", "sh", image, "-c", loop], capture_output=True, text=True)
        vals = res.stdout.split()
        if len(vals) != len(ends):
            sys.exit(f"pair {pair}: want {len(ends)} values, got {len(vals)}: {res.stderr[:500]}")
        rows += [(pair, g, k, v) for (k, _), v in zip(ends, vals)]
        print(pair, g, len(ends), vals[-1] if vals else "", file=sys.stderr)

with open(out, "w") as fh:
    fh.write("pair\tgroup\tstage\tfiles\n")
    for r in rows:
        fh.write("\t".join(map(str, r)) + "\n")
