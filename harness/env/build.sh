#!/bin/sh
# Builds the images of the experiment environment (formal-plan.md 3.6).
set -eu
cd "$(dirname "$0")"
export PATH="$HOME/.docker/bin:$PATH"
docker build -t tdd-expt-agent:latest image
docker build -t tdd-expt-netguard:latest netguard
docker build -t tdd-expt-npmproxy:latest -f npmproxy/Dockerfile ..
# The measurement image (F5): the agent image plus the instrumenter, which
# the agent never sees.
docker build -t tdd-expt-metrics:latest ../metrics/instrument
