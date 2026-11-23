# The exploratory hypothesis H_ctx of formal-plan.md 2.9 (DR-112,
# assumption G85): the less of the body the agent had read before its first
# body edit of a stage, the higher the stage's regression rate q_old; and
# the slope is steeper in C than in T. All exploratory: estimates with a
# pair bootstrap percentile interval, no p values, no multiplicity
# correction. Whether an interaction comes from the localisation of changes
# or from the tests guarding the unread code is not claimed (DR-112,
# addendum): the control group writes no tests by instruction, not tests
# late.
#
#   H_ctx      q_old ~ read + T + read:T + log(k), fitted by least squares
#              over the stage ends k >= 2 of both groups; the interaction
#              (the coefficient of read:T, slope_T - slope_C) is positive
#              when C's slope is the steeper (the hypothesised direction:
#              q_old rises as read falls, more so in C).
#   auxiliary  descriptions only: the locality of the changes by group
#              (TouchedFunctionShare and TouchedFiles of DR-102 7), the
#              descriptive model q_old ~ read * locality + log(k) over both
#              groups, and the rows of T, of C with tests and of C without
#              tests at the stage end. Whether a C trial writes tests is
#              decided after the assignment, so the last is not a causal
#              comparison.
#
# Input per trial: reading.tsv (harness/cmd/reading), stage-end.tsv
# (cmd/stageend), design.tsv (cmd/metrics).

source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "prior.R"))

# One trial's rows: the stage ends with both a reading and a stage-end rate,
# numbered in the order the record's plan runs them (G75).
read_reading_trial <- function(dir) {
  rd <- read_tsv(file.path(dir, "reading.tsv"))
  se <- read_tsv(file.path(dir, "stage-end.tsv"))
  if (is.null(rd) || is.null(se)) return(data.frame(stage = integer()))
  d <- merge(rd[, c("stage", "read_first", "read_mean", "body_edits", "compactions", "greps")], se[, c("stage", "q_old")], by = "stage")
  de <- read_tsv(file.path(dir, "design.tsv"))
  for (m in c("TouchedFunctionShare", "TouchedFiles", "TestFiles")) {
    d[[m]] <- if (is.null(de) || is.null(de[[m]])) NA_real_ else de[[m]][match(d$stage, de$stage)]
  }
  d$stage <- renumber_stages(d$stage, record_stage_order(dir))
  d[order(d$stage), , drop = FALSE]
}

# The trials of the accepted pairs of a runs directory (group 1 for T).
read_reading <- function(runs) {
  done <- read.table(file.path(runs, "done.txt"), col.names = c("pair", "type", "attempt"), colClasses = "character")
  rows <- list()
  for (i in seq_len(nrow(done))) for (tr in attempt_trials(file.path(runs, paste0("pair", done$pair[i]), done$attempt[i]))) {
    d <- read_reading_trial(tr$dir)
    if (nrow(d) == 0) next
    d$pair <- done$pair[i]; d$group <- as.integer(tr$group == "T"); d$trial <- paste0(done$pair[i], "-", tr$group)
    rows[[length(rows) + 1]] <- d
  }
  if (length(rows) == 0) return(data.frame(stage = integer(), pair = character(), group = integer(), q_old = numeric(), read_first = numeric()))
  do.call(rbind, rows)
}

# The rows a model uses: stage ends k >= 2 (stage 1 has no older input)
# with the outcome and every predictor.
model_rows <- function(d, vars) {
  d <- d[d$stage >= 2, , drop = FALSE]
  d[stats::complete.cases(d[, c("q_old", vars), drop = FALSE]), , drop = FALSE]
}

# The estimates of H_ctx for one reading measure x: the slopes of q_old on
# x in C and T and the interaction (slope_T - slope_C). With group NA (the
# pilot, pooled) only the pooled slope. NA when the fit is not identified.
ctx_estimate <- function(d, x = "read_first") {
  pooled <- all(is.na(d$group))
  d <- model_rows(d, if (pooled) x else c(x, "group"))
  d$read <- d[[x]]; d$lk <- log(d$stage)
  if (pooled) {
    if (nrow(d) < 3 || length(unique(d$read)) < 2) return(c(slope = NA_real_))
    b <- coef(lm(q_old ~ read + lk, data = d))
    return(c(slope = unname(b["read"])))
  }
  na <- c(slope_C = NA_real_, slope_T = NA_real_, interaction = NA_real_)
  if (nrow(d) < 5 || !all(c(0, 1) %in% d$group)) return(na)
  if (any(vapply(split(d$read, d$group), function(r) length(unique(r)) < 2, logical(1)))) return(na)
  b <- coef(lm(q_old ~ read * group + lk, data = d))
  if (anyNA(b[c("read", "read:group")])) return(na)
  c(slope_C = unname(b["read"]), slope_T = unname(b["read"] + b["read:group"]), interaction = unname(b["read:group"]))
}

# Resamples whole pairs with replacement, each copy a new pair.
resample_pair_trials <- function(d) {
  pairs <- unique(d$pair)
  pick <- sample(pairs, length(pairs), replace = TRUE)
  do.call(rbind, lapply(seq_along(pick), function(i) { s <- d[d$pair == pick[i], , drop = FALSE]; s$pair <- paste0("b", i); s }))
}

# Each estimate of fn with its pair bootstrap percentile interval; n_pairs
# is the number of pairs with rows, failed the replicates where the
# estimate was not identified (left out of the interval).
boot_table <- function(d, fn, B = 1000, seed = 1, level = 0.95) {
  set.seed(seed)
  est <- fn(d)
  boot <- if (length(unique(d$pair)) > 0) vapply(seq_len(B), function(b) fn(resample_pair_trials(d)), est) else matrix(NA_real_, length(est), B)
  boot <- matrix(boot, nrow = length(est))
  out <- do.call(rbind, lapply(seq_along(est), function(j) {
    z <- boot[j, ]; ok <- !is.na(z)
    q <- if (any(ok)) quantile(z[ok], c((1 - level) / 2, (1 + level) / 2), names = FALSE) else c(NA, NA)
    data.frame(term = names(est)[j], estimate = unname(est[j]), lo = q[1], hi = q[2], failed = sum(!ok), stringsAsFactors = FALSE)
  }))
  out$n_pairs <- length(unique(d$pair))
  out
}

# H_ctx for both reading measures: read_first (the main measure) and
# read_mean (the mean over the stage's body edits).
ctx_table <- function(d, B = 1000, seed = 1) {
  do.call(rbind, lapply(c("read_first", "read_mean"), function(x) {
    t <- boot_table(d, function(s) ctx_estimate(s, x), B, seed)
    cbind(measure = x, n_rows = nrow(model_rows(d, if (all(is.na(d$group))) x else c(x, "group"))), t, stringsAsFactors = FALSE)
  }))
}

# The locality of the changes by group (all when pooled): each trial's mean
# over its stage ends k >= 2, then the group's median and quartiles.
locality_summary <- function(d, metrics = c("TouchedFunctionShare", "TouchedFiles")) {
  d <- d[d$stage >= 2, , drop = FALSE]
  out <- list()
  for (m in metrics) for (g in split(d, group_label(d$group))) {
    means <- vapply(split(g[[m]], g$trial), function(x) if (all(is.na(x))) NA_real_ else mean(x, na.rm = TRUE), numeric(1))
    means <- means[!is.na(means)]
    out[[length(out) + 1]] <- data.frame(group = group_label(g$group[1]), metric = m, trials = length(means),
      median = if (length(means)) median(means) else NA_real_,
      q1 = if (length(means)) quantile(means, 0.25, names = FALSE) else NA_real_,
      q3 = if (length(means)) quantile(means, 0.75, names = FALSE) else NA_real_, stringsAsFactors = FALSE)
  }
  do.call(rbind, out)
}

# The descriptive model of the auxiliary question over both groups:
# q_old ~ read + locality + read:locality + log(k). A negative read slope
# that flattens as the changes get more local shows as an interaction of
# the opposite sign to the read slope for TouchedFunctionShare (a larger
# share is less local).
local_estimate <- function(d, locality = "TouchedFunctionShare", x = "read_first") {
  d <- model_rows(d, c(x, locality))
  na <- c(read = NA_real_, locality = NA_real_, interaction = NA_real_)
  if (nrow(d) < 5 || length(unique(d[[x]])) < 2 || length(unique(d[[locality]])) < 2) return(na)
  d$read <- d[[x]]; d$loc <- d[[locality]]; d$lk <- log(d$stage)
  b <- coef(lm(q_old ~ read * loc + lk, data = d))
  if (anyNA(b[c("read", "loc", "read:loc")])) return(na)
  c(read = unname(b["read"]), locality = unname(b["loc"]), interaction = unname(b["read:loc"]))
}

local_table <- function(d, B = 1000, seed = 1) {
  do.call(rbind, lapply(c("TouchedFunctionShare", "TouchedFiles"), function(l) {
    cbind(locality = l, boot_table(d, function(s) local_estimate(s, l), B, seed), stringsAsFactors = FALSE)
  }))
}

# The rows of T, of C with test files at the stage end and of C without
# them: rows, medians of the reading, the locality and q_old. A description
# only (DR-112 addendum): writing tests in C is not assigned.
tests_summary <- function(d) {
  d <- d[d$stage >= 2 & !is.na(d$group), , drop = FALSE]
  if (nrow(d) == 0) return(data.frame())
  d$class <- ifelse(d$group == 1, "T", ifelse(is.na(d$TestFiles), "C unknown", ifelse(d$TestFiles > 0, "C with tests", "C without tests")))
  med <- function(x) if (all(is.na(x))) NA_real_ else median(x, na.rm = TRUE)
  do.call(rbind, lapply(split(d, d$class), function(s) data.frame(class = s$class[1], rows = nrow(s), trials = length(unique(s$trial)),
    read_first = med(s$read_first), TouchedFunctionShare = med(s$TouchedFunctionShare), TouchedFiles = med(s$TouchedFiles),
    q_old = med(s$q_old), stringsAsFactors = FALSE)))
}
