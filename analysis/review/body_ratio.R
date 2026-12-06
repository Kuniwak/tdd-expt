# Body files and changed files per stage relative to them (review, item 1).
# Exploratory; formal-plan.md 3.7 has no such metric.
#
# Usage: Rscript review/body_ratio.R <model runs dir> <out dir>
# Reads <out dir>/body-files.tsv (review/body_files.py: pair, group, stage,
# files) and <model runs dir>/design/design-pairs.tsv (TouchedFiles and
# PropagationCost of T and C per pair and stage). Writes into <out dir>:
#   body-trials.tsv    per trial: last completed stage, body files there,
#                      propagation cost there, mean changed files over stages
#                      2..last, that over the body files at the last stage
#                      (a), and the mean over stages 2..last of changed files
#                      at k over body files at the end of k (b)
#   body-summary.tsv   per group: body files at the last stage (min,
#                      quartiles, max, mean); per pair T/C ratios of (a) and
#                      (b) at the last stage both trials completed: median
#                      ratio and pair bootstrap percentile interval of the
#                      median (B = 1000, set.seed(1), design.R median_interval
#                      on log ratios)
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "design.R"))

args <- commandArgs(trailingOnly = TRUE)
runs <- args[1]; out <- args[2]
bf <- read.delim(file.path(out, "body-files.tsv"), colClasses = c(pair = "character", group = "character"))
dp <- read.delim(file.path(runs, "design", "design-pairs.tsv"), colClasses = c(pair = "character"))
long <- function(metric) {
  x <- dp[dp$metric == metric, ]
  rbind(data.frame(pair = x$pair, group = "T", stage = x$stage, v = x$T), data.frame(pair = x$pair, group = "C", stage = x$stage, v = x$C))
}
tf <- long("TouchedFiles"); names(tf)[4] <- "touched"
pc <- long("PropagationCost"); names(pc)[4] <- "pc"
m <- merge(merge(bf, tf, by = c("pair", "group", "stage"), all.x = TRUE), pc, by = c("pair", "group", "stage"), all.x = TRUE)
m <- m[!is.na(m$touched) | m$stage == 1, ]

trial_values <- function(s, upto) {
  s <- s[s$stage <= upto, ]
  late <- s[s$stage >= 2 & !is.na(s$touched) & !is.na(s$files) & s$files > 0, ]
  last <- s[s$stage == max(s$stage), ]
  data.frame(last_stage = last$stage, body_files = last$files, propagation_cost = last$pc,
             mean_touched = mean(late$touched), a = mean(late$touched) / last$files, b = mean(late$touched / late$files))
}
keys <- unique(m[, c("pair", "group")])
trials <- do.call(rbind, lapply(seq_len(nrow(keys)), function(i) {
  s <- m[m$pair == keys$pair[i] & m$group == keys$group[i], ]
  cbind(keys[i, ], trial_values(s, max(s$stage)))
}))
trials <- trials[order(trials$pair, trials$group), ]
write.table(trials, file.path(out, "body-trials.tsv"), sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")

# Pair ratios at the last stage both trials completed (the "last" point of 3.7).
pairs <- unique(m$pair)
ratios <- do.call(rbind, lapply(pairs, function(p) {
  st <- min(trials$last_stage[trials$pair == p])
  tv <- trial_values(m[m$pair == p & m$group == "T", ], st)
  cv <- trial_values(m[m$pair == p & m$group == "C", ], st)
  data.frame(pair = p, stage = st, log_a = log(tv$a / cv$a), log_b = log(tv$b / cv$b),
             log_files = log(tv$body_files / cv$body_files), log_touched = log(tv$mean_touched / cv$mean_touched))
}))
set.seed(1)
rows <- list()
for (g in c("T", "C")) {
  x <- trials$body_files[trials$group == g]
  q <- quantile(x, c(0, .25, .5, .75, 1), names = FALSE)
  rows[[length(rows) + 1]] <- data.frame(what = paste0("body files at last stage, ", g), n = length(x), median = q[3], lo = NA, hi = NA,
                                         min = q[1], q1 = q[2], q3 = q[4], max = q[5], mean = mean(x))
}
for (v in c("log_files", "log_touched", "log_a", "log_b")) {
  s <- median_interval(ratios[[v]], 1000)
  rows[[length(rows) + 1]] <- data.frame(what = paste0("T/C ratio of ", sub("log_", "", v)), n = s[["n"]], median = exp(s[["median"]]),
                                         lo = exp(s[["lo"]]), hi = exp(s[["hi"]]), min = NA, q1 = NA, q3 = NA, max = NA, mean = NA)
}
write.table(do.call(rbind, rows), file.path(out, "body-summary.tsv"), sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")
write.table(ratios, file.path(out, "body-pairs.tsv"), sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")
