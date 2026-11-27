# The design metrics of the main experiment (formal-plan.md 3.7 and 2.8,
# DR-102). Writes into <out dir>:
#   design-pairs.tsv     every pair's T, C and difference per metric and stage
#   design-summary.tsv   median and pair bootstrap interval per metric and time point
#   design.pdf           the figures of 3.7
#   f5.pdf, f5-limits.tsv  F5 against the fixed agent's cost and the stops at
#                        its limits (G9 as DR-107 revised it, G8 as DR-108)
#   design-prediction.tsv  the coefficients of 2.8 (unless <cost.tsv> is "-")
#
#   f5-skipped.tsv       with f5=precondition only: the inputs left out (DR-128)
#
# Usage: Rscript run_design.R <runs dir> <cost.tsv | -> <out dir> [n | -] [B] [milestones] [stage_plan=<file>] [f5=precondition]
# f5=precondition reads the F5 rows of the sensitivity analysis of DR-128
# (design.R, f5_file); give it an out dir of its own.
# n is the last stage (43 unless stages were cut, 3.4); B the bootstrap
# replicates (B_boot of assumption G24); milestones "k,k,..." (those of
# the cut with this n unless given; stages.R, G75).
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "design.R"))

args <- commandArgs(trailingOnly = TRUE)
# stage_plan=<stage-plan.txt> anywhere after the runs dir: n and the
# milestones of that plan of 3.4 (stages.R), in place of [n] and [milestones].
f5_arg <- grepl("^f5=", args)
f5 <- if (any(f5_arg)) sub("^f5=", "", args[f5_arg][1]) else "primary"
args <- args[!f5_arg]
planned <- grepl("^stage_plan=", args)
plan_file <- if (any(planned)) sub("^stage_plan=", "", args[planned][1]) else NULL
args <- args[!planned]
if (length(args) < 3) stop("usage: run_design.R <runs dir> <cost.tsv | -> <out dir> [n] [B] [milestones] [stage_plan=<file>]")
if (!is.null(plan_file) && (length(args) >= 4 && args[4] != "-" || length(args) >= 6)) stop("give stage_plan= or n and milestones, not both")
n <- if (length(args) >= 4 && args[4] != "-") as.integer(args[4]) else 43
B <- if (length(args) >= 5) as.integer(args[5]) else 1000
plan <- if (!is.null(plan_file)) stage_plan_from_file(plan_file) else
  stage_plan(n, milestones = if (length(args) >= 6) as.numeric(strsplit(args[6], ",", fixed = TRUE)[[1]]) else NULL)
n <- plan$n
out <- args[3]
dir.create(out, showWarnings = FALSE, recursive = TRUE)

design <- read_design(args[1], f5)
sd <- stage_diffs(design)
pd <- point_diffs(sd, plan$milestones)
summary <- design_summary(pd, B = B)
write.table(sd, file.path(out, "design-pairs.tsv"), sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")
write.table(summary, file.path(out, "design-summary.tsv"), sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")
plot_design(sd, pd, summary, file.path(out, "design.pdf"), points = plan$milestones)
plot_f5(design, file.path(out, "f5.pdf"))
write.table(f5_limit_hits(design), file.path(out, "f5-limits.tsv"), sep = "\t", quote = FALSE, row.names = FALSE)
if (f5 == "precondition") write.table(f5_skipped(design), file.path(out, "f5-skipped.tsv"), sep = "\t", quote = FALSE, row.names = FALSE)
if (args[2] != "-") {
  cost <- read.delim(args[2], colClasses = c(pair = "character", trial = "character", type = "character", metric = "character"))
  tab <- prediction_table(design, cost, n = n, B = B)
  write.table(tab, file.path(out, "design-prediction.tsv"), sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")
}
