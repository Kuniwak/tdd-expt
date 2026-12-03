# The compliance breakdown of DR-106 metrics 4 to 7 (formal-plan.md 2.6,
# assumption G63), shown as DR-102 shows the design metrics: the within-pair
# difference (T - C for shares, log((T + 1) / (C + 1)) for counts), every
# pair as a point, the course over the stages, and the median with a pair
# bootstrap 95% interval. Exploratory: no p-values, no wins and losses.
#
# Input: per trial, compliance-secondary.json of harness/cmd/compliance (the
# secondary results, apart from compliance.json, which holds what the
# decision of pilot a uses) and the "red" object of replay-summary.json of
# harness/cmd/replay (G87). A record whose secondary results failed
# ({"error": ...}) or are missing gives NA (assumption G73).

source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "design.R"))

# Values per trial, over the whole record (time point "trial").
trial_kinds <- c(
  # metric 4: shares of the events with an implementation point (sum 1)
  TestFirstShare = "diff", DeemedShare = "diff", TestLastShare = "diff", NoTestShare = "diff",
  # and the number of events without one
  NoImplementation = "count",
  # metric 5: after minus before the first automatic compaction
  RhoPlusChange = "diff", RhoMinusChange = "diff",
  # metric 6: edits per episode (granularity, uniformity) and the runs
  GranularityMedian = "count", GranularitySD = "count", Episodes = "count",
  TestRuns = "count", CheckRuns = "count", UnverifiedEdits = "count",
  # metric 7
  RefactorShare = "diff", BodyEdits = "count",
  # the breakdown of 2.6 added before the freeze (DR-114, G87): test-first
  # rates of the request and the counterexample events, the share of the
  # test runs that ran every test, the share of the test-first events with a
  # failing test in the window (cmd/replay) and the test-first events whose
  # window had no observed run
  RhoPlusRequest = "diff", RhoMinusRequest = "diff", RhoPlusCounterexample = "diff", RhoMinusCounterexample = "diff",
  WholeTestRunShare = "diff", RedShare = "diff", RedUnobserved = "count",
  # G63-3: the stages left out of the course for want of a judged event
  UnjudgedStages = "count"
)

# Values per stage (time points "last" and the milestones).
stage_kinds <- c(RhoPlus = "diff", RhoMinus = "diff", TestLastShare = "diff", NoTestShare = "diff", RefactorShare = "diff")

num <- function(x) if (is.null(x) || length(x) == 0) NA_real_ else as.numeric(x)

# share of k among n; NA when n is 0.
share <- function(k, n) ifelse(n > 0, k / n, NA_real_)

# The trial-level values of one compliance-secondary.json (parsed by
# jsonlite) and the red windows of the record's replay-summary.json (r, its
# "red" object or NULL); NA when they hold no results.
trial_values <- function(j, r = NULL) {
  if (is.null(j$kinds)) j$kinds <- list(test_first = NA_real_, deemed = NA_real_, test_last = NA_real_, no_test = NA_real_)
  k <- j$kinds
  n <- k$test_first + k$deemed + k$test_last + k$no_test
  change <- function(field) {
    a <- j$compaction$after; b <- j$compaction$before
    if (is.null(a) || is.null(b)) NA_real_ else num(a[[field]]) - num(b[[field]])
  }
  g <- j$granularity; ref <- j$refactoring
  kind <- function(k, field) num(j$by_kind[[k]][[field]])
  unjudged <- if (is.data.frame(j$by_stage)) sum(j$by_stage$judged == 0) else if (is.null(j$error)) 0 else NA_real_
  data.frame(
    TestFirstShare = share(k$test_first, n), DeemedShare = share(k$deemed, n),
    TestLastShare = share(k$test_last, n), NoTestShare = share(k$no_test, n),
    NoImplementation = num(k$no_implementation),
    RhoPlusChange = change("rho_plus"), RhoMinusChange = change("rho_minus"),
    GranularityMedian = num(g$median_edits), GranularitySD = num(g$sd_edits), Episodes = num(g$episodes),
    TestRuns = num(g$test_runs), CheckRuns = num(g$check_runs), UnverifiedEdits = num(g$unverified_edits),
    RefactorShare = num(ref$share), BodyEdits = num(ref$body_edits),
    RhoPlusRequest = kind("request", "rho_plus"), RhoMinusRequest = kind("request", "rho_minus"),
    RhoPlusCounterexample = kind("counterexample", "rho_plus"), RhoMinusCounterexample = kind("counterexample", "rho_minus"),
    WholeTestRunShare = if (is.null(g$whole_test_runs)) NA_real_ else share(num(g$whole_test_runs), num(g$test_runs)),
    RedShare = num(r$share), RedUnobserved = if (is.null(r)) NA_real_ else num(r$test_first) - num(r$observed),
    UnjudgedStages = unjudged)
}

# The red windows of a record (the "red" object of replay-summary.json that
# cmd/replay writes after cmd/compliance; G87), or NULL.
read_red <- function(rec) {
  path <- file.path(rec, "replay-summary.json")
  if (!file.exists(path)) return(NULL)
  jsonlite::fromJSON(path)$red
}

# The stage-level values of one compliance-secondary.json: a row per stage with an
# event or a body edit.
stage_values <- function(j) {
  s <- j$by_stage
  rows <- if (is.data.frame(s) && nrow(s) > 0) {
    n <- s$test_first + s$deemed + s$test_last + s$no_test
    data.frame(stage = as.integer(s$stage), RhoPlus = as.numeric(s$rho_plus), RhoMinus = as.numeric(s$rho_minus),
               TestLastShare = share(s$test_last, n), NoTestShare = share(s$no_test, n))
  } else data.frame(stage = integer(), RhoPlus = numeric(), RhoMinus = numeric(), TestLastShare = numeric(), NoTestShare = numeric())
  r <- j$refactoring$by_stage
  ref <- if (is.data.frame(r) && nrow(r) > 0) data.frame(stage = as.integer(r$stage), RefactorShare = as.numeric(r$share))
         else data.frame(stage = integer(), RefactorShare = numeric())
  out <- merge(rows, ref, by = "stage", all = TRUE)
  out[order(out$stage), , drop = FALSE]
}

# The trials of the accepted pairs (done.txt lines "<pair> <type> <attempt>"):
# list(trials = a row per trial, stages = a row per trial and stage), with
# pair, type, group (1 = T) and trial ("<pair>-T" or "<pair>-C").
read_compliance <- function(runs) {
  done <- read.table(file.path(runs, "done.txt"), col.names = c("pair", "type", "attempt"), colClasses = "character")
  trials <- list(); stages <- list(); failed <- 0
  for (i in seq_len(nrow(done))) for (tr in attempt_trials(file.path(runs, paste0("pair", done$pair[i]), done$attempt[i]))) {
    g <- tr$group
    j <- read_secondary(tr$dir)
    if (!is.null(j$error)) failed <- failed + 1
    id <- data.frame(pair = done$pair[i], type = done$type[i], group = as.integer(g == "T"), trial = paste0(done$pair[i], "-", g), stringsAsFactors = FALSE)
    trials[[length(trials) + 1]] <- cbind(id, trial_values(j, read_red(tr$dir)))
    s <- stage_values(j)
    if (nrow(s) > 0) stages[[length(stages) + 1]] <- cbind(id[rep(1, nrow(s)), ], s, row.names = NULL)
  }
  list(trials = do.call(rbind, trials), stages = if (length(stages) > 0) do.call(rbind, stages) else NULL, failed = failed)
}

# The secondary results of a record: list(error = ...) when cmd/compliance
# could not compute them or the file is missing. The stages are numbered in
# the order the record's plan runs them (its stage-plan.txt; G75).
read_secondary <- function(rec) {
  path <- file.path(rec, "compliance-secondary.json")
  if (!file.exists(path)) return(list(error = "missing"))
  j <- jsonlite::fromJSON(path)
  order <- record_stage_order(rec)
  if (is.data.frame(j$by_stage) && nrow(j$by_stage) > 0) j$by_stage$stage <- renumber_stages(j$by_stage$stage, order)
  if (is.data.frame(j$refactoring$by_stage) && nrow(j$refactoring$by_stage) > 0)
    j$refactoring$by_stage$stage <- renumber_stages(j$refactoring$by_stage$stage, order)
  j
}

# The within-pair differences of the trial-level values: pair, type, point
# ("trial"), metric, T, C, diff.
trial_diffs <- function(trials) {
  out <- list()
  for (p in unique(trials$pair)) {
    t <- trials[trials$pair == p & trials$group == 1, , drop = FALSE]
    c <- trials[trials$pair == p & trials$group == 0, , drop = FALSE]
    if (nrow(t) != 1 || nrow(c) != 1) next
    for (m in names(trial_kinds)) out[[length(out) + 1]] <- data.frame(
      pair = p, type = t$type, point = "trial", metric = m, T = t[[m]], C = c[[m]],
      diff = pair_diff(t[[m]], c[[m]], trial_kinds[[m]]), stringsAsFactors = FALSE)
  }
  do.call(rbind, out)
}

# The within-pair differences of the stage-level values at every stage both
# trials of a pair have a row for: pair, type, stage, metric, T, C, diff.
compliance_stage_diffs <- function(stages) {
  if (is.null(stages)) return(NULL)
  out <- list()
  for (p in unique(stages$pair)) {
    t <- stages[stages$pair == p & stages$group == 1, , drop = FALSE]
    c <- stages[stages$pair == p & stages$group == 0, , drop = FALSE]
    common <- sort(intersect(t$stage, c$stage))
    if (length(common) == 0) next
    t <- t[match(common, t$stage), , drop = FALSE]; c <- c[match(common, c$stage), , drop = FALSE]
    for (m in names(stage_kinds)) out[[length(out) + 1]] <- data.frame(
      pair = p, type = t$type[1], stage = common, metric = m, T = t[[m]], C = c[[m]],
      diff = pair_diff(t[[m]], c[[m]], stage_kinds[[m]]), stringsAsFactors = FALSE)
  }
  do.call(rbind, out)
}

# The stage-level differences at the time points of DR-102: "last" (the
# last stage both trials have a row for, per pair) and the milestones.
compliance_points <- function(sd, points = milestones) {
  if (is.null(sd)) return(NULL)
  point_diffs(sd, points)
}

# One row per metric and time point: n pairs used, missing (pairs left out
# because a value is NA on either side; G63-3), median, interval.
compliance_summary <- function(td, pd, B = 1000, seed = 1) {
  set.seed(seed)
  rows <- rbind(td[, c("metric", "point", "diff")], if (!is.null(pd)) pd[, c("metric", "point", "diff")])
  kinds <- c(trial_kinds, stage_kinds)
  keys <- unique(rows[, c("metric", "point")])
  out <- do.call(rbind, lapply(seq_len(nrow(keys)), function(i) {
    x <- rows$diff[rows$metric == keys$metric[i] & rows$point == keys$point[i]]
    s <- median_interval(x, B)
    level <- if (keys$point[i] == "trial") "trial" else "stage"
    kind <- if (level == "trial") trial_kinds[[keys$metric[i]]] else stage_kinds[[keys$metric[i]]]
    data.frame(level = level, metric = keys$metric[i], kind = kind, point = keys$point[i],
               n = s[["n"]], missing = sum(is.na(x)), median = s[["median"]], lo = s[["lo"]], hi = s[["hi"]], stringsAsFactors = FALSE)
  }))
  out[order(out$level != "trial", match(out$metric, names(kinds)), out$point != "last", out$point), ]
}

kind_label <- function(kind) switch(kind, count = "log((T + 1) / (C + 1))", diff = "T - C", ratio = "log(T / C)")

# The figures: the trial-level differences of every pair with the median
# and interval, then, per stage-level metric, every pair at the time points
# and every pair's course over the stages with the median of the stage.
plot_compliance <- function(td, sd, pd, summary, file, points = milestones) {
  pdf(file, width = 11, height = 4.5)
  on.exit(dev.off())
  par(mfrow = c(1, 2), mar = c(4, 4, 3, 1))
  for (m in names(trial_kinds)) {
    d <- td$diff[td$metric == m]
    if (all(is.na(d))) { plot.new(); title(paste(m, "(no pair)")); next }
    stripchart(d, vertical = TRUE, method = "jitter", pch = 16, col = "#2a78d680", ylab = kind_label(trial_kinds[[m]]), main = paste(m, "(trial)"))
    abline(h = 0, col = "grey")
    r <- summary[summary$metric == m & summary$point == "trial", ]
    if (nrow(r) == 1 && !is.na(r$median)) { segments(1, r$lo, 1, r$hi, lwd = 2); points(1, r$median, pch = 18, cex = 2) }
  }
  if (is.null(sd)) return(invisible(file))
  for (m in names(stage_kinds)) {
    label <- kind_label(stage_kinds[[m]])
    p <- pd[pd$metric == m, ]
    pts <- unique(c("last", paste0("M", points)))
    pts <- pts[pts %in% p$point]
    if (length(pts) > 0 && any(!is.na(p$diff))) {
      x <- match(p$point, pts)
      plot(jitter(x, 0.3), p$diff, xaxt = "n", xlim = c(0.5, length(pts) + 0.5), xlab = "", ylab = label, main = m, pch = 16, col = "#2a78d680")
      axis(1, seq_along(pts), pts)
      abline(h = 0, col = "grey")
      s <- summary[summary$metric == m & summary$level == "stage", ]
      for (k in seq_along(pts)) {
        r <- s[s$point == pts[k], ]
        if (nrow(r) == 1 && !is.na(r$median)) { segments(k, r$lo, k, r$hi, lwd = 2); points(k, r$median, pch = 18, cex = 2) }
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
