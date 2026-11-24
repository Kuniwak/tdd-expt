# The primary analysis of the main experiment (formal-plan.md 2.1 to 2.4, 4.1).
# Writes into <out dir>:
#   primary.tsv          estimate, interval, p value and Holm's decision per hypothesis
#   primary.txt          the sentences of 4.1
#   primary-<set>.tsv/.txt  the same without the marked pairs, for each
#                        sensitivity set (formal-plan.md 3.6, G45)
#   marks.tsv            the marks of every pair and their counts
#
# Usage: Rscript run_primary.R <cost.tsv> <out dir> [key=value ...]
#   B_perm=2000 B_boot=1000 se=model|boot seed=1
#   interval=boot|model  the intervals of 4.1 and the effect standard errors
#                        of 2.6 from the pair bootstrap (boot) or from the
#                        model's standard errors (model, when run_timing.R
#                        projects more than 24 hours; 2.3). The permutation
#                        test is the same either way.
#   timing=<timing.txt>  the output of run_timing.R: the interval of its line
#                        "run_primary.R: interval=..."; an interval= given
#                        too must be the same, or the script stops (G138)
#   n=43 center=<centre of l_k> milestones=<k,k,...>   the stages after a cut
#                        of 3.4 (stages 4..n; the centre and milestones of
#                        that cut unless given; G35, G75)
#   stage_plan=<stage-plan.txt>   n and the milestones of the plan the trials
#                        ran (harness/cmd/paircount), in place of n= and milestones=
#   mde=<tsv with metric, param, mde>   the MDE of 3.5 for the sentences
#   runs=<runs dir> hostmon=<hostmon-report TSV>   enable the sensitivity sets
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "primary.R"))
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "exclude.R"))

args <- commandArgs(trailingOnly = TRUE)
if (length(args) < 2) stop("usage: run_primary.R <cost.tsv> <out dir> [key=value ...]")
opt <- list(B_perm = "2000", B_boot = "1000", se = "model", seed = "1")
for (a in args[-(1:2)]) { kv <- strsplit(a, "=", fixed = TRUE)[[1]]; opt[[kv[1]]] <- paste(kv[-1], collapse = "=") }
opt$interval <- choose_interval(opt$interval, opt$timing)
out <- args[2]
dir.create(out, showWarnings = FALSE, recursive = TRUE)
tsv <- read.delim(args[1], colClasses = c(pair = "character", trial = "character", type = "character", metric = "character"))
mdes <- if (!is.null(opt$mde)) read.delim(opt$mde, colClasses = c(metric = "character", param = "character")) else NULL
plan <- plan_from_options(opt)
n <- plan$n

run <- function(data, suffix) {
  tab <- primary_table(data, B_perm = as.integer(opt$B_perm), B_boot = as.integer(opt$B_boot), se = opt$se, seed = as.integer(opt$seed),
                       interval = opt$interval, stages = plan$stages, center = plan$center, milestones = plan$milestones)
  write.table(tab, file.path(out, paste0("primary", suffix, ".tsv")), sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")
  writeLines(statements(tab, mdes, n), file.path(out, paste0("primary", suffix, ".txt")))
}
run(tsv, "")
if (!is.null(opt$runs)) {
  marks <- exclusion_marks(opt$runs, opt$hostmon)
  write.table(marks, file.path(out, "marks.tsv"), sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")
  print(mark_counts(marks))
  for (set in c("host", "typescript", "both")) {
    drop <- excluded_pairs(marks, set)
    if (length(drop) > 0) run(drop_pairs(tsv, drop), paste0("-without-", set))
  }
}
