# Metrics added after comparing with prior TDD studies (DR-106 metrics 1,
# 2, 3 and 8; formal-plan.md 2.6; assumption G64). All exploratory: values,
# within-pair differences with a pair bootstrap interval, group
# descriptions and scatter plots against cost; no wins, no p values.
#
#   1  regression: q_r(k) and the counterexamples split into inputs that use
#      the stage's element (new), earlier elements only (old), and inputs
#      outside the generator's language (invalid);
#   2  the subject's own tests: statement and branch coverage, excluding
#      stage ends without tests (cov_*) or counting them as 0 (cov_*0), and
#      the correctness of what the tests expect of parse (expect);
#   3  counterexamples written into the body (overfit_*), and the blinded
#      coding of special cases (codes of harness/cmd/style -scheme overfit);
#   8  the blinded coding of the test form (-scheme testform).
#
# Input per trial: stage-end.tsv and counterexamples.tsv (cmd/stageend),
# subject-tests.jsonl (cmd/subjecttests), overfit.tsv (cmd/overfit); the
# cost TSV of cmd/dataset; a coding directory of cmd/style.

source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "design.R"))

# How the within-pair difference of each metric is taken (as in G49).
prior_kinds <- c(
  q = "diff", q_new = "diff", q_old = "diff", q_invalid = "diff",
  ce_new = "count", ce_old = "count", ce_invalid = "count",
  cov_stmt = "diff", cov_branch = "diff", cov_stmt0 = "diff", cov_branch0 = "diff", expect = "diff",
  overfit_exact = "count", overfit_norm = "count"
)

read_tsv <- function(path) {
  if (!file.exists(path)) return(NULL)
  d <- read.delim(path, na.strings = "NA")
  if (nrow(d) == 0) return(NULL)
  d$stage <- as.integer(d$stage)
  d
}

# The rates of the subject's own tests (G64): a stage end without test
# files has no coverage (cov_*) or coverage 0 (cov_*0); tests npm test
# cannot run, and coverage without counters, are NA either way.
subject_test_rates <- function(path) {
  if (!file.exists(path)) return(NULL)
  rows <- lapply(readLines(path), jsonlite::fromJSON)
  if (length(rows) == 0) return(NULL)
  rate <- function(r, num, den) {
    n <- r[[num]] %||% NA; d <- r[[den]] %||% NA
    if (is.na(n) || is.na(d) || d == 0) NA_real_ else n / d
  }
  out <- do.call(rbind, lapply(rows, function(r) {
    observed <- isTRUE(r$coverage_observed)
    stmt <- if (observed) rate(r, "statements_covered", "statements_total") else NA_real_
    br <- if (observed) rate(r, "branches_covered", "branches_total") else NA_real_
    none <- identical(r$status, "none")
    data.frame(stage = as.integer(r$stage), tests_status = r$status, cov_stmt = stmt, cov_branch = br,
               cov_stmt0 = if (none) 0 else stmt, cov_branch0 = if (none) 0 else br,
               expect = rate(r, "expect_agreed", "expect_judged"), stringsAsFactors = FALSE)
  }))
  out[!duplicated(out$stage, fromLast = TRUE), ]
}

# One trial's rows: a row per completed stage found in any of the files,
# with the counterexamples of the stage (0 when none was sent), numbered in
# the order the record's plan runs them.
read_prior_trial <- function(dir) {
  se <- read_tsv(file.path(dir, "stage-end.tsv"))
  if (!is.null(se)) se <- se[, c("stage", "q", "q_new", "q_old", "q_invalid")]
  st <- subject_test_rates(file.path(dir, "subject-tests.jsonl"))
  of <- read_tsv(file.path(dir, "overfit.tsv"))
  if (!is.null(of)) of <- data.frame(stage = of$stage, overfit_candidates = of$candidates, overfit_exact = of$exact, overfit_norm = of$normalized)
  parts <- Filter(Negate(is.null), list(se, st, of))
  if (length(parts) == 0) return(data.frame(stage = integer()))
  d <- Reduce(function(a, b) merge(a, b, by = "stage", all = TRUE), parts)
  ce <- read_tsv(file.path(dir, "counterexamples.tsv"))
  for (m in c("ce_new", "ce_old", "ce_invalid")) {
    d[[m]] <- if (is.null(ce)) 0 else { v <- ce[[m]][match(d$stage, ce$stage)]; ifelse(is.na(v), 0, v) }
  }
  # The stages in the order the record's plan runs them (G75).
  d$stage <- renumber_stages(d$stage, record_stage_order(dir))
  d[order(d$stage), , drop = FALSE]
}

# The trials of the accepted pairs of a runs directory, as read_design.
read_prior <- function(runs) {
  done <- read.table(file.path(runs, "done.txt"), col.names = c("pair", "type", "attempt"), colClasses = "character")
  rows <- list()
  for (i in seq_len(nrow(done))) for (tr in attempt_trials(file.path(runs, paste0("pair", done$pair[i]), done$attempt[i]))) {
    g <- tr$group
    d <- read_prior_trial(tr$dir)
    if (nrow(d) == 0) next
    d$pair <- done$pair[i]; d$type <- done$type[i]; d$group <- as.integer(g == "T"); d$trial <- paste0(done$pair[i], "-", g)
    rows[[length(rows) + 1]] <- d
  }
  cols <- unique(unlist(lapply(rows, names)))
  do.call(rbind, lapply(rows, function(d) { for (m in setdiff(cols, names(d))) d[[m]] <- NA; d[cols] }))
}

# Drops the group labels, for the pilot, which is not looked at by group
# (G56): every summary and figure then pools both groups.
pool <- function(d) { d$group <- NA_integer_; d }

group_label <- function(g) ifelse(is.na(g), "all", ifelse(g == 1, "T", "C"))

# Each group's distribution of every metric at each trial's last completed
# stage ("last") and at the milestones: trials, median, quartiles.
group_summary <- function(d, points = milestones, metrics = intersect(names(prior_kinds), names(d))) {
  last <- do.call(rbind, lapply(split(d, d$trial), function(s) s[s$stage == max(s$stage), , drop = FALSE]))
  last$point <- "last"
  at <- d[d$stage %in% points, , drop = FALSE]
  at$point <- if (nrow(at) > 0) paste0("M", at$stage) else character(0)
  all <- rbind(last, at)
  all$g <- group_label(all$group)
  out <- list()
  for (m in metrics) for (key in split(seq_len(nrow(all)), list(all$g, all$point), drop = TRUE)) {
    x <- all[[m]][key]; x <- x[!is.na(x)]
    out[[length(out) + 1]] <- data.frame(group = all$g[key[1]], metric = m, point = all$point[key[1]], n = length(x),
      median = if (length(x)) median(x) else NA_real_, q1 = if (length(x)) quantile(x, 0.25, names = FALSE) else NA_real_,
      q3 = if (length(x)) quantile(x, 0.75, names = FALSE) else NA_real_, stringsAsFactors = FALSE)
  }
  out <- do.call(rbind, out)
  out[order(match(out$metric, names(prior_kinds)), out$point != "last", out$point, out$group), ]
}

# The points of the scatter of DR-103 for one metric and one cost metric:
# a point per trial and stage with the stage's cost (x) and the metric (y).
scatter_data <- function(d, cost, metric, cost_metric) {
  cs <- cost[cost$metric == cost_metric, ]
  x <- cs$cost[match(paste(d$trial, d$stage), paste(cs$trial, cs$stage))]
  out <- data.frame(pair = d$pair, trial = d$trial, group = d$group, stage = d$stage, x = x, y = d[[metric]])
  out[!is.na(out$x) & !is.na(out$y) & out$x > 0, ]
}

# The trial-level points: the trial's cumulative cost over every stage in
# the cost TSV (x) and the mean of the metric over its stages (y).
trial_scatter_data <- function(d, cost, metric, cost_metric) {
  cs <- cost[cost$metric == cost_metric, ]
  out <- do.call(rbind, lapply(split(d, d$trial), function(s) {
    y <- s[[metric]]; y <- y[!is.na(y)]
    if (length(y) == 0) return(NULL)
    data.frame(pair = s$pair[1], trial = s$trial[1], group = s$group[1], x = sum(cs$cost[cs$trial == s$trial[1]]), y = mean(y))
  }))
  if (is.null(out)) return(data.frame(pair = character(), trial = character(), group = integer(), x = numeric(), y = numeric()))
  out[out$x > 0, ]
}

group_colour <- function(g) ifelse(is.na(g), "#555555a0", ifelse(g == 1, "#2a78d6a0", "#eb6834a0"))

# The figures: per metric and cost metric, the stage points (both trials of
# a pair at a stage joined by a line) and the trial points, cost on a log
# axis; colours by group (grey when pooled). No fitted lines, no tests.
plot_prior <- function(d, cost, file, metrics = intersect(names(prior_kinds), names(d))) {
  pdf(file, width = 11, height = 4.5)
  on.exit(dev.off())
  unit <- c(tok = "dollars", time = "seconds")
  for (m in metrics) for (cm in c("tok", "time")) {
    par(mfrow = c(1, 2), mar = c(4, 4, 3, 1))
    s <- scatter_data(d, cost, m, cm)
    if (nrow(s) > 0) {
      plot(s$x, s$y, log = "x", pch = 16, col = group_colour(s$group), xlab = paste("stage cost,", unit[[cm]]), ylab = m, main = paste(m, "by stage"))
      if (!all(is.na(s$group))) for (key in split(seq_len(nrow(s)), list(s$pair, s$stage), drop = TRUE)) {
        if (length(key) == 2) segments(s$x[key[1]], s$y[key[1]], s$x[key[2]], s$y[key[2]], col = "#00000030")
      }
    } else plot.new()
    t <- trial_scatter_data(d, cost, m, cm)
    if (nrow(t) > 0) {
      plot(t$x, t$y, log = "x", pch = 16, col = group_colour(t$group), xlab = paste("cumulative cost,", unit[[cm]]), ylab = paste("mean", m), main = paste(m, "by trial"))
      if (!all(is.na(t$group))) for (key in split(seq_len(nrow(t)), t$pair)) {
        if (length(key) == 2) segments(t$x[key[1]], t$y[key[1]], t$x[key[2]], t$y[key[2]], col = "#00000030")
      }
    } else plot.new()
  }
  invisible(file)
}

# ---- blinded codings (metrics 3 and 8) ----

# The codes of a coding directory joined with its key: id, pair, group,
# stage, category. Read only after the coding and the review are done (G51).
read_codes <- function(dir) {
  key <- read.delim(file.path(dir, "key.tsv"), colClasses = "character")
  codes <- read.delim(file.path(dir, "codes.tsv"), colClasses = "character", quote = "")
  d <- merge(key, codes[, c("id", "category")], by = "id")
  m <- regmatches(d$record, regexec("pair([^/]+)/[^/]+/[^/]+/?$", d$record))
  d$pair <- vapply(m, function(x) if (length(x) == 2) x[2] else NA_character_, character(1))
  # The group of the record in either layout (records.R, DR-109).
  d$group <- vapply(d$record, record_group, character(1), USE.NAMES = FALSE)
  d$group[is.na(d$pair)] <- NA_character_
  d$pair[is.na(d$group)] <- NA_character_
  d$stage <- as.integer(d$stage)
  d[, c("id", "pair", "group", "stage", "category")]
}

# Items per group, time point (a milestone "M<k>", otherwise the trial's
# last completed stage, "last") and category.
code_table <- function(codes, pooled = FALSE) {
  # "last" is every trial's last coded stage, milestone or not (G167).
  trial <- paste(codes$pair, codes$group)
  last <- codes[codes$stage == ave(codes$stage, trial, FUN = max), ]
  last$point <- rep("last", nrow(last))
  at <- codes[codes$stage %in% milestones, ]
  at$point <- if (nrow(at) > 0) paste0("M", at$stage) else character(0)
  codes <- rbind(last, at)
  if (pooled) codes$group <- "all"
  out <- aggregate(list(n = rep(1L, nrow(codes))), by = list(group = codes$group, point = codes$point, category = codes$category), FUN = sum)
  out[order(out$point != "last", out$point, out$group, out$category), ]
}

# The T and C categories of each pair at each stage both were coded at.
code_pairs <- function(codes) {
  t <- codes[codes$group == "T", ]; c <- codes[codes$group == "C", ]
  both <- merge(t, c, by = c("pair", "stage"), suffixes = c(".T", ".C"))
  if (nrow(both) == 0) return(data.frame(stage = integer(), T = character(), C = character(), n = integer()))
  aggregate(list(n = rep(1L, nrow(both))), by = list(stage = both$stage, T = both$category.T, C = both$category.C), FUN = sum)
}
