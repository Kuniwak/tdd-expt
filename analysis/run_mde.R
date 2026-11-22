# The MDE after the pilot (formal-plan.md 3.5, assumption G23): variance
# components from the pilot's stages 4..5 and the calibration's stages 4..43,
# pooled without group terms, then the MDE of gamma and delta for |P| pairs.
# The pilot's stage 5 is a temporary milestone (formal-plan.md 3.3).
#
# Usage: Rscript run_mde.R <pilot cost.tsv> <calibration cost.tsv> <|P|> [reps]
# It prints no group estimate: the group column is set to 0 before fitting.
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "mde.R"))

args <- commandArgs(trailingOnly = TRUE)
if (length(args) < 3) stop("usage: run_mde.R <pilot cost.tsv> <calibration cost.tsv> <|P|> [reps]")
n_pairs <- as.integer(args[3])
reps <- if (length(args) >= 4) as.integer(args[4]) else 200

# Rows of one metric for the pooled fit; source names the pairs apart.
pooled_rows <- function(path, metric, source, temporary_milestone) {
  t <- read.delim(path)
  t <- t[t$metric == metric & t$stage >= first_stage & t$stage <= last_stage, ]
  if (nrow(t) == 0) return(NULL)
  data.frame(pair = paste0(source, t$pair), trial = paste0(source, t$trial), group = 0, type = t$type,
             stage = t$stage, y = log(t$cost), cens = t$cens,
             milestone = as.numeric(t$stage %in% milestones | t$stage %in% temporary_milestone))
}

for (metric in c("tok", "time")) {
  d <- rbind(pooled_rows(args[1], metric, "pilot-", 5), pooled_rows(args[2], metric, "calibration-", integer()))
  vc <- variance_components(d)
  cat(sprintf("%s: rows %d, sv %.3f, su0 %.3f, su1 %.3f, rho %.2f, se %.3f, phi %.2f, components %s\n",
              metric, nrow(d), vc$sv, vc$su0, vc$su1, vc$rho, vc$se, vc$phi, paste(names(vc$flags)[vc$flags == 1], collapse = " ")))
  for (which in c("group", "group_l")) {
    cat(sprintf("  MDE of %s with %d pairs: %.2f\n", which, n_pairs, mde(vc, n_pairs, which, reps = reps)))
  }
}
