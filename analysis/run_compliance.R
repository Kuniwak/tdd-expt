# The compliance breakdown of DR-106 metrics 4 to 7 (formal-plan.md 2.6,
# assumption G63). Writes into <out dir>:
#   compliance-trials.tsv    every pair's T, C and difference of the trial-level values
#   compliance-stages.tsv    the same for the stage-level values, per stage
#   compliance-summary.tsv   median and pair bootstrap interval per metric and time point,
#                            with the pairs left out for a missing value (G63-3)
# It reads each record's compliance-secondary.json and, for the red in the
# window, the replay-summary.json that cmd/replay writes after cmd/compliance
# (G87).
#   compliance.pdf           the figures
#
# Usage: Rscript run_compliance.R <runs dir> <out dir> [n | -] [B] [milestones] [stage_plan=<file>]
# n is the last stage (43 unless stages were cut); B the bootstrap
# replicates (B_boot of assumption G24); milestones "k,k,..." (those of the
# cut with this n unless given; stages.R, G75).
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "compliance.R"))

args <- commandArgs(trailingOnly = TRUE)
# stage_plan=<stage-plan.txt> anywhere after the runs dir: n and the
# milestones of that plan of 3.4 (stages.R), in place of [n] and [milestones].
planned <- grepl("^stage_plan=", args)
plan_file <- if (any(planned)) sub("^stage_plan=", "", args[planned][1]) else NULL
args <- args[!planned]
if (length(args) < 2) stop("usage: run_compliance.R <runs dir> <out dir> [n] [B] [milestones] [stage_plan=<file>]")
if (!is.null(plan_file) && (length(args) >= 3 && args[3] != "-" || length(args) >= 5)) stop("give stage_plan= or n and milestones, not both")
n <- if (length(args) >= 3 && args[3] != "-") as.integer(args[3]) else 43
B <- if (length(args) >= 4) as.integer(args[4]) else 1000
plan <- if (!is.null(plan_file)) stage_plan_from_file(plan_file) else
  stage_plan(n, milestones = if (length(args) >= 5) as.numeric(strsplit(args[5], ",", fixed = TRUE)[[1]]) else NULL)
n <- plan$n
out <- args[2]
dir.create(out, showWarnings = FALSE, recursive = TRUE)

d <- read_compliance(args[1])
if (d$failed > 0) message(d$failed, " trial(s) without secondary results (compliance-secondary.json has an error or is missing); their values are NA")
td <- trial_diffs(d$trials)
sd <- compliance_stage_diffs(d$stages)
pd <- compliance_points(sd, plan$milestones)
summary <- compliance_summary(td, pd, B = B)
write.table(td, file.path(out, "compliance-trials.tsv"), sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")
if (!is.null(sd)) write.table(sd, file.path(out, "compliance-stages.tsv"), sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")
write.table(summary, file.path(out, "compliance-summary.tsv"), sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")
plot_compliance(td, sd, pd, summary, file.path(out, "compliance.pdf"), points = plan$milestones)
