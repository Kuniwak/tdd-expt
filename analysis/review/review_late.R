# The late comparison of formal-plan.md 2.6 (stages 20..n), as
# secondary.R form_sensitivity fits it, with delta kept as well as gamma
# (the registered analysis reports gamma only; delta here is exploratory, for
# the review). Same data rows, centre (mean of log k over 20..n), milestones,
# pair bootstrap (B_boot, percentile, set.seed(seed + 1)).
#
# Usage: Rscript review/review_late.R <cost.tsv> <metric> <out tsv> [stage_plan=<file>] [B_boot=1000] [seed=1]
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "secondary.R"))

args <- commandArgs(trailingOnly = TRUE)
opt <- list(B_boot = "1000", seed = "1")
for (a in args[-(1:3)]) { kv <- strsplit(a, "=", fixed = TRUE)[[1]]; opt[[kv[1]]] <- paste(kv[-1], collapse = "=") }
plan <- plan_from_options(opt)
tsv <- read.delim(args[1], colClasses = c(pair = "character", trial = "character", type = "character", metric = "character"))
late <- late_first_stage:plan$n
d <- primary_data(tsv, args[2], late, mean(log(late)), plan$milestones)
e <- estimate(d)[c("group", "group_l")]
set.seed(as.integer(opt$seed) + 1)
boot <- bootstrap(d, as.integer(opt$B_boot))
ci <- percentile_interval(boot)
res <- data.frame(analysis = sprintf("late %d..%d", min(late), max(late)), metric = args[2], param = c("gamma", "delta"),
                  estimate = unname(e), lo = ci[1, ], hi = ci[2, ], center = mean(log(late)),
                  pairs = length(unique(d$pair)), boot_failed = sum(!complete.cases(boot)))
write.table(res, args[3], sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")
