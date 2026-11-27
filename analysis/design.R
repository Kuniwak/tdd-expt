# Design metrics (formal-plan.md 3.7 and 2.8, DR-102).
#
# 3.7: every metric is reported as values, without wins and losses: the
# within-pair difference (log ratio T/C or T - C), every pair as a point,
# its course over the stages, and the median with a pair bootstrap 95%
# interval, at the last stage both trials reached and at the milestones.
# 2.8: whether a metric at the end of stage k predicts the per-stage cost
# of stages k+1..k+5 (exploratory, observational).
#
# Input: per trial, design.tsv of harness/cmd/metrics (a row per completed
# stage, a column per metric) and testability.jsonl (F5); the cost TSV of
# harness/cmd/dataset for 2.8.

`%||%` <- function(a, b) if (is.null(a)) b else a

# How the within-pair difference of each metric is taken (assumption G49):
#   ratio: log(T / C), for sizes that are positive whenever defined;
#   count: log((T + 1) / (C + 1)), for counts and sizes that can be 0;
#   diff:  T - C, for shares, rates and steps that can be negative.
metric_kinds <- c(
  # F1
  SLOC = "ratio", McCabeSum = "ratio", McCabeMean = "ratio", McCabeMax = "ratio",
  RegexCount = "count", RegexChars = "count", RegexOperators = "count",
  McCabeMaxShare = "diff", RegexStructural = "count", RegexMaxChars = "count",
  # F2
  TouchedFiles = "count", TouchedFunctions = "count", Rework = "diff", CoChange = "diff",
  PropagationCost = "diff", TouchedFunctionShare = "diff", McCabeMaxGrowth = "diff", McCabeMaxGrowthPos = "count",
  # the additional rework rate with the changes undone inside a stage, and
  # its note (G2 as DR-108 revised it)
  ReworkWithin = "diff", BranchSwitches = "count",
  # F3, F4
  Duplication = "diff", TypeEscapes = "count",
  # Shape of the code
  NamedFunctions = "count", MutualRecursionMax = "count", SelfRecursion = "count", NewFunctionLines = "diff",
  # Test units against named functions
  TestFiles = "count", TestSuites = "count", TestCases = "count",
  TestFilesGrowth = "diff", TestSuitesGrowth = "diff", TestCasesGrowth = "diff", NamedFunctionsGrowth = "diff",
  # F5; the fixed agent's cost and hours (G9 as DR-107 revised it)
  Coverage = "diff", Quality = "diff", Fragility = "diff", FixedAgentCost = "ratio", FixedAgentWall = "ratio"
)

# Metrics measured on the change of a stage, also reported as their mean
# over stages 2..k (audit 8, assumption G49) under the name <metric>_mean.
change_metrics <- c("TouchedFiles", "TouchedFunctions", "TouchedFunctionShare", "Rework", "ReworkWithin", "NewFunctionLines",
                    "McCabeMaxGrowth", "TestFilesGrowth", "TestSuitesGrowth", "TestCasesGrowth", "NamedFunctionsGrowth")

all_kinds <- c(metric_kinds, setNames(metric_kinds[change_metrics], paste0(change_metrics, "_mean")))

# The milestones of formal-plan.md 1.2 (recomputed when stages are cut, 3.5).
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "stages.R"))
# The records of an attempt and their groups, in either layout (DR-109).
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "records.R"))

# The within-pair difference of one metric; NA when either value is NA or
# outside the kind's domain.
pair_diff <- function(t, c, kind) {
  bad <- is.na(t) | is.na(c)
  out <- switch(kind,
    ratio = { bad <- bad | t <= 0 | c <= 0; log(t / c) },
    count = { bad <- bad | t < 0 | c < 0; log((t + 1) / (c + 1)) },
    diff = t - c,
    stop("unknown kind: ", kind))
  out[bad] <- NA_real_
  out
}

# Adds <metric>_mean: the mean of the metric over stages 2..k (NA values
# dropped; NA when none is left).
with_means <- function(d) {
  d <- d[order(d$stage), , drop = FALSE]
  for (m in intersect(change_metrics, names(d))) {
    d[[paste0(m, "_mean")]] <- vapply(d$stage, function(k) {
      x <- d[[m]][d$stage >= 2 & d$stage <= k]
      x <- x[!is.na(x)]
      if (length(x) == 0) NA_real_ else mean(x)
    }, numeric(1))
  }
  d
}

# The F5 rates of one trial from testability.jsonl (assumptions G9 to G11):
# Coverage = branches covered / total, Quality = agreed / judged calls,
# Fragility = broken / passing tests. The last line of a stage wins; a rate
# without a measurement or a denominator is NA.
#
# DR-107 (G9) drops the fixed budget as the speed axis: the coverage and the
# quality reached are shown against what the fixed agent spent, so the
# rows also carry FixedAgentCost (reported dollars), FixedAgentWall (hours)
# and LimitHit (1 when the agent stopped at a limit of G8, 0 otherwise).
f5_rates <- function(path) {
  empty <- data.frame(stage = integer(), Coverage = numeric(), Quality = numeric(), Fragility = numeric(),
                      FixedAgentCost = numeric(), FixedAgentWall = numeric(), LimitHit = integer(), OracleSkipped = integer())
  if (!file.exists(path)) return(empty)
  rows <- lapply(readLines(path), jsonlite::fromJSON)
  if (length(rows) == 0) return(empty)
  rate <- function(r, num, den) {
    n <- r[[num]] %||% NA; d <- r[[den]] %||% NA
    if (is.na(n) || is.na(d) || d == 0) NA_real_ else n / d
  }
  out <- do.call(rbind, lapply(rows, function(r) data.frame(
    stage = as.integer(r$stage),
    Coverage = if (isTRUE(r$coverage_observed)) rate(r, "branches_covered", "branches_total") else NA_real_,
    Quality = rate(r, "quality_agreed", "quality_judged"),
    Fragility = rate(r, "fragile_broken", "fragile_passing"),
    FixedAgentCost = as.numeric(r$reported_cost %||% NA),
    FixedAgentWall = as.numeric(r$agent_wall_s %||% NA) / 3600,
    LimitHit = if (is.null(r$reported_cost) && is.null(r$limit_hit)) NA_integer_ else as.integer(nzchar(r$limit_hit %||% "")),
    OracleSkipped = as.integer(r$oracle_skipped %||% 0L))))
  out[!duplicated(out$stage, fromLast = TRUE), ]
}

# The file of a record's F5 rows. "primary" is testability.jsonl (G118: a
# record whose measurement failed is missing from the stage it failed on).
# "precondition" is the sensitivity analysis of DR-128: a record whose
# primary measurement failed (testability-error.txt) is read from
# testability-precondition.jsonl, measured again with the inputs the
# oracles or the recognizer cannot decide left out; every other record
# keeps its primary rows, which are the same under both rules.
f5_file <- function(dir, f5 = "primary") {
  if (!f5 %in% c("primary", "precondition")) stop("f5 must be primary or precondition")
  if (f5 == "precondition" && file.exists(file.path(dir, "testability-error.txt")))
    return(file.path(dir, "testability-precondition.jsonl"))
  file.path(dir, "testability.jsonl")
}

# The inputs the sensitivity analysis of DR-128 left out, over both groups:
# the measured time points, the inputs left out, and the trials with any.
f5_skipped <- function(design) {
  m <- design[!is.na(design$OracleSkipped), ]
  data.frame(points = nrow(m), skipped = sum(m$OracleSkipped), trials_with_skips = length(unique(m$trial[m$OracleSkipped > 0])))
}

# One trial's rows: design.tsv with the F5 columns joined by stage and the
# stage means of the change metrics. The stages are numbered in the order
# the record's plan runs them (its stage-plan.txt; G75). f5 chooses the F5
# rows (f5_file).
read_trial <- function(dir, f5 = "primary") {
  d <- read.delim(file.path(dir, "design.tsv"), na.strings = "NA")
  d$stage <- as.integer(d$stage)
  m <- merge(d, f5_rates(f5_file(dir, f5)), by = "stage", all.x = TRUE)
  m$stage <- renumber_stages(m$stage, record_stage_order(dir))
  with_means(m[order(m$stage), ])
}

# The trials of the accepted pairs of a runs directory (done.txt lines
# "<pair> <type> <attempt>"), stacked with pair, type, group (1 = T) and
# trial ("<pair>-T" or "<pair>-C", as harness/cmd/dataset names them).
read_design <- function(runs, f5 = "primary") {
  done <- read.table(file.path(runs, "done.txt"), col.names = c("pair", "type", "attempt"), colClasses = "character")
  rows <- list()
  for (i in seq_len(nrow(done))) for (tr in attempt_trials(file.path(runs, paste0("pair", done$pair[i]), done$attempt[i]))) {
    g <- tr$group
    d <- read_trial(tr$dir, f5)
    d$pair <- done$pair[i]; d$type <- done$type[i]; d$group <- as.integer(g == "T"); d$trial <- paste0(done$pair[i], "-", g)
    rows[[length(rows) + 1]] <- d
  }
  cols <- unique(unlist(lapply(rows, names)))
  do.call(rbind, lapply(rows, function(d) { for (m in setdiff(cols, names(d))) d[[m]] <- NA; d[cols] }))
}

# The within-pair differences of every metric at every stage both trials of
# a pair completed: pair, type, stage, metric, T, C, diff. kinds names the
# metrics and how each difference is taken.
stage_diffs <- function(design, kinds = all_kinds) {
  metrics <- intersect(names(kinds), names(design))
  out <- list()
  for (p in unique(design$pair)) {
    t <- design[design$pair == p & design$group == 1, , drop = FALSE]
    c <- design[design$pair == p & design$group == 0, , drop = FALSE]
    common <- sort(intersect(t$stage, c$stage))
    if (length(common) == 0) next
    t <- t[match(common, t$stage), , drop = FALSE]; c <- c[match(common, c$stage), , drop = FALSE]
    for (m in metrics) out[[length(out) + 1]] <- data.frame(
      pair = p, type = t$type[1], stage = common, metric = m, T = t[[m]], C = c[[m]],
      diff = pair_diff(t[[m]], c[[m]], kinds[[m]]), stringsAsFactors = FALSE)
  }
  do.call(rbind, out)
}

# The differences at the time points of 3.7: "last" (the last stage both
# trials completed, per pair) and each milestone both completed ("M19", ...).
point_diffs <- function(sd, points = milestones) {
  last <- do.call(rbind, lapply(split(sd, sd$pair), function(s) s[s$stage == max(s$stage), , drop = FALSE]))
  last$point <- "last"
  at <- sd[sd$stage %in% points, , drop = FALSE]
  at$point <- if (nrow(at) > 0) paste0("M", at$stage) else character(0)
  rbind(last, at)
}

# The median of the differences and its pair bootstrap percentile interval.
# NA differences are left out; n is the number of pairs used.
median_interval <- function(x, B = 1000, level = 0.95) {
  x <- x[!is.na(x)]
  if (length(x) == 0) return(c(n = 0, median = NA, lo = NA, hi = NA))
  boot <- vapply(seq_len(B), function(b) median(sample(x, length(x), replace = TRUE)), numeric(1))
  q <- quantile(boot, c((1 - level) / 2, (1 + level) / 2), names = FALSE)
  c(n = length(x), median = median(x), lo = q[1], hi = q[2])
}

# The table of 3.7: one row per metric and time point.
design_summary <- function(pd, B = 1000, seed = 1, kinds = all_kinds) {
  set.seed(seed)
  keys <- unique(pd[, c("metric", "point")])
  out <- do.call(rbind, lapply(seq_len(nrow(keys)), function(i) {
    x <- pd$diff[pd$metric == keys$metric[i] & pd$point == keys$point[i]]
    s <- median_interval(x, B)
    data.frame(metric = keys$metric[i], kind = kinds[[keys$metric[i]]], point = keys$point[i],
               n = s[["n"]], median = s[["median"]], lo = s[["lo"]], hi = s[["hi"]], stringsAsFactors = FALSE)
  }))
  out[order(match(out$metric, names(kinds)), out$point != "last", out$point), ]
}

# The figures of 3.7, one page per metric: every pair's difference at each
# time point with the median and interval, and every pair's course over the
# stages with the median of the stage.
plot_design <- function(sd, pd, summary, file, kinds = all_kinds, points = milestones) {
  pdf(file, width = 11, height = 4.5)
  on.exit(dev.off())
  for (m in intersect(names(kinds), unique(sd$metric))) {
    par(mfrow = c(1, 2), mar = c(4, 4, 3, 1))
    label <- switch(kinds[[m]], ratio = "log(T / C)", count = "log((T + 1) / (C + 1))", diff = "T - C")
    p <- pd[pd$metric == m, ]
    pts <- unique(c("last", paste0("M", points)))
    pts <- pts[pts %in% p$point]
    if (length(pts) > 0 && any(!is.na(p$diff))) {
      x <- match(p$point, pts)
      plot(jitter(x, 0.3), p$diff, xaxt = "n", xlim = c(0.5, length(pts) + 0.5), xlab = "", ylab = label, main = m, pch = 16, col = "#2a78d680")
      axis(1, seq_along(pts), pts)
      abline(h = 0, col = "grey")
      s <- summary[summary$metric == m, ]
      for (j in seq_along(pts)) {
        r <- s[s$point == pts[j], ]
        if (nrow(r) == 1 && !is.na(r$median)) { segments(j, r$lo, j, r$hi, lwd = 2); points(j, r$median, pch = 18, cex = 2) }
      }
    } else plot.new()
    q <- sd[sd$metric == m & !is.na(sd$diff), ]
    if (nrow(q) > 0) {
      plot(range(q$stage), range(q$diff), type = "n", xlab = "stage", ylab = label, main = paste(m, "by stage"))
      abline(h = 0, col = "grey")
      for (pr in unique(q$pair)) { s <- q[q$pair == pr, ]; lines(s$stage, s$diff, col = "#eb683460") }
      med <- tapply(q$diff, q$stage, median)
      lines(as.numeric(names(med)), med, lwd = 3)
    } else plot.new()
  }
  invisible(file)
}

# ---- F5 against the fixed agent's cost (G9 as DR-107 revised it) ----

# The measurements of F5 and how many stopped at a limit of G8 (DR-108).
f5_limit_hits <- function(design) {
  x <- design$LimitHit[!is.na(design$LimitHit)]
  data.frame(measured = length(x), hit = sum(x))
}

# The points of the F5 scatter: a row per trial, stage and axis (Coverage,
# Quality) where both the rate and the fixed agent's cost are known.
f5_points <- function(design) {
  out <- list()
  for (a in c("Coverage", "Quality")) {
    if (!a %in% names(design)) next
    d <- design[!is.na(design[[a]]) & !is.na(design$FixedAgentCost), , drop = FALSE]
    if (nrow(d) == 0) next
    out[[a]] <- data.frame(pair = d$pair, group = d$group, trial = d$trial, stage = d$stage, axis = a,
                           value = d[[a]], cost = d$FixedAgentCost, stringsAsFactors = FALSE)
  }
  if (length(out) == 0) return(data.frame(pair = character(), group = integer(), trial = character(), stage = integer(),
                                          axis = character(), value = numeric(), cost = numeric()))
  do.call(rbind, unname(out))
}

# The F5 figure: per axis and stage, the rate reached against the fixed
# agent's cost (log), T and C in their own marks and the two trials of a
# pair joined by a line. The within-pair differences are in stage_diffs.
plot_f5 <- function(design, file) {
  pts <- f5_points(design)
  grDevices::pdf(file, width = 7, height = 5)
  on.exit(grDevices::dev.off())
  if (nrow(pts) == 0) { plot.new(); title("F5: no measurement"); return(invisible()) }
  for (a in unique(pts$axis)) for (k in sort(unique(pts$stage[pts$axis == a]))) {
    p <- pts[pts$axis == a & pts$stage == k, ]
    plot(p$cost, p$value, log = "x", pch = ifelse(p$group == 1, 19, 1), ylim = c(0, 1),
         xlab = "fixed agent's cost (dollars, log)", ylab = a, main = sprintf("F5 %s at stage %d", a, k))
    for (q in unique(p$pair)) { s <- p[p$pair == q, ]; if (nrow(s) == 2) lines(s$cost, s$value, col = "grey") }
    legend("bottomright", legend = c("T", "C"), pch = c(19, 1), bty = "n")
  }
}

# ---- 2.8: does a metric predict the cost of the next five stages? ----

# The metric's value as a predictor: log for ratio, log(x + 1) for count,
# as is for diff (assumption G50).
predictor_value <- function(x, kind) {
  switch(kind, ratio = ifelse(x > 0, log(x), NA_real_), count = ifelse(x >= 0, log(x + 1), NA_real_), diff = x)
}

# Rows of 2.8 for one design metric and one cost metric: a row per trial and
# stage k in first..(n - 5) where the metric is defined at the end of k;
# y is the mean log per-stage cost of the observed stages among k+1..k+5 (a
# truncated stage enters at its lower bound; assumption G50), complete is
# TRUE when all five are observed and none is truncated, and now is the log
# cost of stage k. A stage truncated at a cost of 0 is not observed (G141).
# x is standardized over the rows.
prediction_data <- function(design, cost, metric, cost_metric, n = 43, first = 4, window = 5) {
  cs <- informative_rows(cost[cost$metric == cost_metric, ])
  key <- paste(cs$trial, cs$stage)
  d <- design[!is.na(design[[metric]]) & design$stage >= first & design$stage <= n - window, ]
  rows <- lapply(seq_len(nrow(d)), function(i) {
    future <- match(paste(d$trial[i], d$stage[i] + seq_len(window)), key)
    future <- future[!is.na(future)]
    if (length(future) == 0) return(NULL)
    now <- match(paste(d$trial[i], d$stage[i]), key)
    data.frame(pair = d$pair[i], trial = d$trial[i], group = d$group[i], stage = d$stage[i],
               x = predictor_value(d[[metric]][i], all_kinds[[metric]]),
               y = mean(log(cs$cost[future])),
               complete = length(future) == window && all(cs$cens[future] == 0),
               now = if (is.na(now)) NA_real_ else log(cs$cost[now]), stringsAsFactors = FALSE)
  })
  out <- do.call(rbind, rows)
  if (is.null(out)) return(NULL)
  out <- out[!is.na(out$x), ]
  if (nrow(out) < 3 || sd(out$x) == 0) return(NULL)
  out$x <- (out$x - mean(out$x)) / sd(out$x)
  out
}

# The coefficient of x in y ~ x + stage (fixed) + group (fixed) + pair
# (random), by nlme; adjust_now adds the cost of stage k (sensitivity).
# Falls back to the same model without the pair effect when lme fails, and
# returns NA when that fails too.
prediction_coef <- function(d, adjust_now = FALSE) {
  if (adjust_now) d <- d[!is.na(d$now), ]
  f <- if (adjust_now) y ~ x + now + factor(stage) + group else y ~ x + factor(stage) + group
  if (length(unique(d$stage)) < 2) f <- update(f, . ~ . - factor(stage))
  if (length(unique(d$group)) < 2) f <- update(f, . ~ . - group)
  fit <- tryCatch(nlme::lme(f, random = ~ 1 | pair, data = d, method = "ML"), error = function(e) NULL)
  if (!is.null(fit)) return(nlme::fixef(fit)[["x"]])
  fit <- tryCatch(lm(f, data = d), error = function(e) NULL)
  if (is.null(fit) || is.na(coef(fit)[["x"]])) NA_real_ else coef(fit)[["x"]]
}

# Resamples pairs with replacement; a pair drawn twice gets distinct ids.
resample_pair_rows <- function(d) {
  pairs <- unique(d$pair)
  drawn <- sample(pairs, length(pairs), replace = TRUE)
  do.call(rbind, lapply(seq_along(drawn), function(i) { s <- d[d$pair == drawn[i], ]; s$pair <- paste0(s$pair, "#", i); s }))
}

# The estimate and its pair bootstrap percentile interval.
prediction_estimate <- function(d, B = 1000, adjust_now = FALSE) {
  est <- prediction_coef(d, adjust_now)
  boot <- vapply(seq_len(B), function(b) prediction_coef(resample_pair_rows(d), adjust_now), numeric(1))
  ok <- boot[!is.na(boot)]
  q <- if (length(ok) > 0) quantile(ok, c(0.025, 0.975), names = FALSE) else c(NA, NA)
  c(estimate = est, lo = q[1], hi = q[2], failed = sum(is.na(boot)), rows = nrow(d), pairs = length(unique(d$pair)))
}

# The table of 2.8: one row per design metric, cost metric and fit
# (primary; complete windows only; adjusted for the cost of stage k),
# ordered by the absolute primary estimate within each cost metric.
prediction_table <- function(design, cost, metrics = intersect(names(all_kinds), names(design)), n = 43, B = 1000, seed = 1) {
  set.seed(seed)
  out <- list()
  for (cm in c("tok", "time")) for (m in metrics) {
    d <- prediction_data(design, cost, m, cm, n = n)
    if (is.null(d)) next
    fits <- list(primary = list(d, FALSE), complete = list(d[d$complete, ], FALSE), adjusted = list(d, TRUE))
    for (f in names(fits)) {
      dd <- fits[[f]][[1]]
      e <- if (nrow(dd) >= 3) prediction_estimate(dd, B, fits[[f]][[2]]) else c(estimate = NA, lo = NA, hi = NA, failed = NA, rows = nrow(dd), pairs = length(unique(dd$pair)))
      out[[length(out) + 1]] <- data.frame(cost = cm, metric = m, fit = f, t(e), stringsAsFactors = FALSE)
    }
  }
  tab <- do.call(rbind, out)
  if (is.null(tab)) return(NULL)
  primary <- tab[tab$fit == "primary", c("cost", "metric", "estimate")]
  tab$rank_key <- -abs(primary$estimate[match(paste(tab$cost, tab$metric), paste(primary$cost, primary$metric))])
  tab <- tab[order(tab$cost, tab$rank_key, tab$metric, match(tab$fit, c("primary", "complete", "adjusted"))), ]
  tab$rank_key <- NULL
  rownames(tab) <- NULL
  tab
}
