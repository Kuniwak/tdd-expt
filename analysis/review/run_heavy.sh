#!/bin/sh
# Exploratory re-fits for the review (run from the repository root):
#   item 2: stages 4..41 (milestones 19, 28, 32, 41; centre the mean of log k
#           over 4..41), tok and time, the three models
#   item 6: Haiku 5.5 with unpriced token counts (review-explore/cost-rawtok.tsv
#           of turns_extract.py), stages 4..43 as the primary model
# B_perm = 2000, B_boot = 1000, seed 1 (formal-plan.md 2.3, 7). Jobs run in
# parallel, one container each; logs go to $LOG (default review-explore/).
set -u
img=tdd-expt-analysis:latest
r() { # <out tsv under /runs> <log> <args...>
  out=$1; log=$2; shift 2
  docker run --rm -v "$PWD/analysis":/analysis -v "$PWD/runs":/runs -e ANALYSIS_DIR=/analysis -w /analysis $img \
    Rscript review/review_primary.R "$@" >"$log" 2>&1 &
}
for m in main sonnet/main haiku/main; do
  for metric in tok time; do
    r x runs/$m/review-explore/primary-4-41-$metric.log /runs/$m/cost.tsv $metric /runs/$m/review-explore/primary-4-41-$metric.tsv n=41 milestones=19,28,32,41
  done
done
r x runs/haiku/main/review-explore/primary-rawtok.log /runs/haiku/main/review-explore/cost-rawtok.tsv tok /runs/haiku/main/review-explore/primary-rawtok.tsv n=43
wait
echo all done
