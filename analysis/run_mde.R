# The MDE after the pilot (formal-plan.md 3.5, assumption G23): variance
# components from the pilot's stages 4..5 and the calibration's stages 4..43,
# pooled without group terms, then the MDE of gamma and delta for |P| pairs.
# The pilot's stage 5 is a temporary milestone (formal-plan.md 3.3).
#
# Usage: Rscript run_mde.R <pilot cost.tsv> <calibration cost.tsv> <|P|> [reps] [key=value ...]
#   n=43 center=<centre of l_k> milestones=<k,k,...>   the simulated stages
#   4..n after a cut of 3.4 (the centre and milestones of that cut unless
#   given; G35, G75), or stage_plan=<stage-plan.txt> for those of the plan.
#   The variance components come from every stage of the pilot and the
#   calibration, as without a cut.
#   seed=1   the simulations use seed + r for replicate r
#   out=<mde.tsv>   also write the MDE as a TSV (metric, param, mde, pairs;
#            gamma for the group term, delta for its slope), the mde= of
#            run_primary.R (G86)
# It prints no group estimate: the group column is set to 0 before fitting.
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "mde.R"))

args <- commandArgs(trailingOnly = TRUE)
if (length(args) < 3) stop("usage: run_mde.R <pilot cost.tsv> <calibration cost.tsv> <|P|> [reps]")
n_pairs <- as.integer(args[3])
rest <- args[-(1:3)]
kv <- grepl("=", rest, fixed = TRUE)
reps <- if (any(!kv)) as.integer(rest[!kv][1]) else 200
opt <- list(seed = "1")
for (a in rest[kv]) { x <- strsplit(a, "=", fixed = TRUE)[[1]]; opt[[x[1]]] <- paste(x[-1], collapse = "=") }
plan <- plan_from_options(opt)

# Rows of one metric for the pooled fit; source names the pairs apart.
pooled_rows <- function(path, metric, source, temporary_milestone) {
  t <- read.delim(path)
  t <- informative_rows(t[t$metric == metric & t$stage >= first_stage & t$stage <= last_stage, ])
  if (nrow(t) == 0) return(NULL)
  data.frame(pair = paste0(source, t$pair), trial = paste0(source, t$trial), group = 0, type = t$type,
             stage = t$stage, y = log(t$cost), cens = t$cens,
             milestone = as.numeric(t$stage %in% milestones | t$stage %in% temporary_milestone))
}

rows <- list()
for (metric in c("tok", "time")) {
  d <- rbind(pooled_rows(args[1], metric, "pilot-", 5), pooled_rows(args[2], metric, "calibration-", integer()))
  vc <- variance_components(d)
  cat(sprintf("%s: rows %d, sv %.3f, su0 %.3f, su1 %.3f, rho %.2f, se %.3f, phi %.2f, components %s\n",
              metric, nrow(d), vc$sv, vc$su0, vc$su1, vc$rho, vc$se, vc$phi, paste(names(vc$flags)[vc$flags == 1], collapse = " ")))
  for (which in c("group", "group_l")) {
    m <- mde(vc, n_pairs, which, reps = reps, plan = plan, seed = as.integer(opt$seed))
    cat(sprintf("  MDE of %s with %d pairs over stages %d..%d: %.2f\n", which, n_pairs, first_stage, plan$n, m))
    rows[[length(rows) + 1]] <- data.frame(metric = metric, param = if (which == "group") "gamma" else "delta", mde = m, pairs = n_pairs)
  }
}
if (!is.null(opt$out)) write.table(do.call(rbind, rows), opt$out, sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")
