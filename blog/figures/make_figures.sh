#!/bin/bash
# make_figures.sh: redraw the report's figures from the run records in runs/.
# Runs matplotlib in Docker (python:3.12-slim with the IPAex font) so nothing
# is installed on the host. Run from anywhere; writes into blog/figures/.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
docker run --rm -v "$root/runs:/runs:ro" -v "$root/blog/figures:/out" -e RUNS=/runs -e OUT=/out \
  python:3.12-slim sh -c '
    apt-get update -qq >/dev/null && apt-get install -y -qq --no-install-recommends fonts-ipaexfont >/dev/null 2>&1
    pip install -q --root-user-action=ignore matplotlib==3.9.2 2>/dev/null
    python /out/make_figures.py'
ls "$root/blog/figures"/*.png
