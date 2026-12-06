# Exploratory re-fits of the primary model (formal-plan.md 2.1, 2.3) for the
# review of the report: one metric per run, with its own stage range.
# Writes <out tsv>: the row of primary_metric for gamma and delta (estimate,
# pair bootstrap percentile interval, studentized permutation p value).
#
# Usage: Rscript review/review_primary.R <cost.tsv> <metric> <out tsv> n=<last stage>
#          milestones=<k,k,...> [center=<centre>] [B_perm=2000] [B_boot=1000] [seed=1]
# The centre defaults to the mean of log k over stages 4..n (stages.R).
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "primary.R"))

args <- commandArgs(trailingOnly = TRUE)
if (length(args) < 3) stop("usage: review_primary.R <cost.tsv> <metric> <out tsv> [key=value ...]")
opt <- list(B_perm = "2000", B_boot = "1000", seed = "1")
for (a in args[-(1:3)]) { kv <- strsplit(a, "=", fixed = TRUE)[[1]]; opt[[kv[1]]] <- paste(kv[-1], collapse = "=") }
plan <- plan_from_options(opt)
tsv <- read.delim(args[1], colClasses = c(pair = "character", trial = "character", type = "character", metric = "character"))
t0 <- Sys.time()
row <- primary_metric(tsv, args[2], B_perm = as.integer(opt$B_perm), B_boot = as.integer(opt$B_boot), se = "model",
                      seed = as.integer(opt$seed), stages = plan$stages, center = plan$center, milestones = plan$milestones,
                      interval = "boot")
row$stages <- paste0(min(plan$stages), "..", max(plan$stages))
row$center <- plan$center
row$milestones <- paste(plan$milestones, collapse = ",")
write.table(row, args[3], sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")
message("done in ", format(Sys.time() - t0))
