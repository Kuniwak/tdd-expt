#!/bin/sh
# Builds the images of the experiment environment (formal-plan.md 3.6).
set -eu
cd "$(dirname "$0")"
export PATH="$HOME/.docker/bin:$PATH"
docker build -t tdd-expt-agent:latest image
docker build -t tdd-expt-netguard:latest netguard
docker build -t tdd-expt-npmproxy:latest -f npmproxy/Dockerfile ..
