# Exploratory aggregates registered before any result was opened:
#   the manipulation check of the models' difficulty (DR-131), and
#   P9, P10 and P14 of the reading of prior TDD findings (DR-133).
# Every value is descriptive: no p-values, no multiplicity correction.
#
# Input: the cost TSV of harness/cmd/dataset (pair, trial, group, stage,
# metric, cost, cens, sendbacks, q, reached, completed, ...), the trial
# records' turns.jsonl, and the compliance values of compliance.R.

source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "stages.R"))
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "records.R"))

# The turns and the output tokens (every model's, subagents included) of
# each stage of one record's turns.jsonl.
turn_stats <- function(rec) {
  path <- file.path(rec, "turns.jsonl")
  empty <- data.frame(stage = integer(), turns = integer(), output = numeric())
  if (!file.exists(path)) return(empty)
  lines <- readLines(path)
  if (length(lines) == 0) return(empty)
  rows <- lapply(lines, function(l) {
    e <- jsonlite::fromJSON(l, simplifyVector = FALSE)
    out <- sum(vapply(e$Turn$Tokens %||% list(), function(t) as.numeric(t$Output %||% 0), numeric(1)))
    data.frame(stage = as.integer(e$Stage), output = out)
  })
  d <- do.call(rbind, rows)
  d$stage <- renumber_stages(d$stage, record_stage_order(rec))
  a <- aggregate(output ~ stage, d, sum)
  a$turns <- as.integer(table(d$stage)[as.character(a$stage)])
  a[order(a$stage), c("stage", "turns", "output")]
}

`%||%` <- function(a, b) if (is.null(a)) b else a

# The turn statistics of the accepted pairs of a runs directory: trial,
# stage, turns, output.
read_turns <- function(runs) {
  done <- read.table(file.path(runs, "done.txt"), col.names = c("pair", "type", "attempt"), colClasses = "character")
  rows <- list()
  for (i in seq_len(nrow(done))) for (tr in attempt_trials(file.path(runs, paste0("pair", done$pair[i]), done$attempt[i]))) {
    s <- turn_stats(tr$dir)
    if (nrow(s) > 0) rows[[length(rows) + 1]] <- cbind(trial = paste0(done$pair[i], "-", tr$group), s, stringsAsFactors = FALSE)
  }
  do.call(rbind, rows)
}

# The manipulation check of DR-131, over both groups of one model: the
# shares of trials that completed the last stage and that were truncated
# (with the median stage truncated at), and the medians per stage of the
# send-backs, the turns, the output tokens and, for reference only, the time
# cost in seconds, all over the observed stages from stage 2 on: a stage a
# trial was truncated at is left out of every median (DR-134).
difficulty <- function(cost, turns) {
  tr <- unique(cost[, c("trial", "completed", "reached")])
  cut <- aggregate(cens ~ trial, cost, function(x) any(x == 1))
  tr <- merge(tr, cut, by = "trial")
  tok <- cost[cost$metric == "tok" & cost$stage >= 2 & cost$cens == 0, ]
  time <- cost[cost$metric == "time" & cost$stage >= 2 & cost$cens == 0, ]
  seen <- paste(tok$trial, tok$stage)
  t2 <- turns[turns$stage >= 2 & paste(turns$trial, turns$stage) %in% seen, ]
  data.frame(
    trials = nrow(tr),
    completed_share = mean(tr$completed == 1),
    truncated_share = mean(tr$cens),
    truncated_stage_median = if (any(tr$cens)) median(tr$reached[tr$cens]) else NA_real_,
    sendbacks_median = median(tok$sendbacks),
    turns_median = median(t2$turns),
    output_median = median(t2$output),
    time_median_s = median(time$cost))
}

# The median of x and its pair bootstrap 95% percentile interval.
median_ci <- function(x, B = 1000, seed = 1) {
  x <- x[!is.na(x)]
  if (length(x) == 0) return(c(n = 0, median = NA, lo = NA, hi = NA))
  set.seed(seed)
  b <- vapply(seq_len(B), function(i) median(sample(x, length(x), replace = TRUE)), numeric(1))
  c(n = length(x), median = median(x), lo = unname(quantile(b, 0.025)), hi = unname(quantile(b, 0.975)))
}

# P9 of DR-133: per pair, the mean within-pair log ratio T/C of the stage
# cost at the stages that change the whole code (the last two, of the modes
# and of the deletion), minus its mean over stages 4 to n - 2; stages where
# either trial is truncated or missing are left out. The median over pairs
# with its interval.
p9 <- function(cost, metric, n = 43, B = 1000, seed = 1) {
  d <- cost[cost$metric == metric & cost$cens == 0, ]
  w <- reshape(d[, c("pair", "stage", "group", "cost")], idvar = c("pair", "stage"), timevar = "group", direction = "wide")
  w <- w[!is.na(w$cost.1) & !is.na(w$cost.0) & w$cost.1 > 0 & w$cost.0 > 0, ]
  w$lr <- log(w$cost.1 / w$cost.0)
  per <- vapply(split(w, w$pair), function(s) {
    late <- s$lr[s$stage %in% c(n - 1, n)]; rest <- s$lr[s$stage >= 4 & s$stage <= n - 2]
    if (length(late) == 0 || length(rest) == 0) NA_real_ else mean(late) - mean(rest)
  }, numeric(1))
  data.frame(metric = metric, t(median_ci(per, B, seed)))
}

# Spearman's correlation of x and y with a bootstrap 95% interval over the
# pairs (both trials of a pair drawn together).
spearman_ci <- function(x, y, pair, B = 1000, seed = 1) {
  ok <- !is.na(x) & !is.na(y)
  x <- x[ok]; y <- y[ok]; pair <- pair[ok]
  if (length(x) < 3) return(c(n = length(x), rho = NA, lo = NA, hi = NA))
  r <- suppressWarnings(cor(x, y, method = "spearman"))
  set.seed(seed)
  ps <- unique(pair)
  b <- vapply(seq_len(B), function(i) {
    idx <- unlist(lapply(sample(ps, length(ps), replace = TRUE), function(p) which(pair == p)))
    suppressWarnings(cor(x[idx], y[idx], method = "spearman"))
  }, numeric(1))
  c(n = length(x), rho = r, lo = unname(quantile(b, 0.025, na.rm = TRUE)), hi = unname(quantile(b, 0.975, na.rm = TRUE)))
}

# The mean stage-end disagreement rate q of each trial over its stages.
trial_q <- function(cost) {
  d <- cost[cost$metric == "tok" & !is.na(cost$q), ]
  if (nrow(d) == 0) return(data.frame(trial = character(), q = numeric()))
  aggregate(q ~ trial, d, mean)
}

# The mean log stage cost of each trial over the observed stages 4 to n.
trial_cost <- function(cost, metric, n = 43) {
  d <- cost[cost$metric == metric & cost$cens == 0 & cost$stage >= 4 & cost$stage <= n & cost$cost > 0, ]
  a <- aggregate(cost ~ trial, d, function(x) mean(log(x)))
  names(a)[2] <- "logcost"
  a
}

# P10 of DR-133: in the T group only, the test-first share against the mean
# q (Fucci et al. 2014: the more conformance, the better the quality).
p10_points <- function(trials, cost) merge(trials[trials$group == 1, c("pair", "trial", "TestFirstShare")], trial_q(cost), by = "trial")

plot_p10 <- function(trials, cost, file) {
  t <- p10_points(trials, cost)
  pdf(file, width = 5, height = 4.5)
  on.exit(dev.off())
  ok <- is.finite(t$TestFirstShare) & is.finite(t$q)
  if (any(ok)) plot(t$TestFirstShare[ok], t$q[ok], pch = 16, xlab = "test-first share (T trials)", ylab = "mean disagreement rate q", main = "P10")
  invisible(file)
}

p10 <- function(trials, cost, B = 1000, seed = 1) {
  t <- p10_points(trials, cost)
  data.frame(x = "TestFirstShare", y = "q", t(spearman_ci(t$TestFirstShare, t$q, t$pair, B, seed)))
}

# P14 of DR-133 (Fucci et al. 2017: granularity and uniformity, not the
# order, go with quality and productivity), over the trials of both groups:
# the median and the standard deviation of the edits per episode against
# the mean q and the mean log token and time costs.
p14 <- function(trials, cost, n = 43, B = 1000, seed = 1) {
  t <- merge(trials[, c("pair", "trial", "GranularityMedian", "GranularitySD", "TestFirstShare")], trial_q(cost), by = "trial", all.x = TRUE)
  t <- merge(t, setNames(trial_cost(cost, "tok", n), c("trial", "tok")), by = "trial", all.x = TRUE)
  t <- merge(t, setNames(trial_cost(cost, "time", n), c("trial", "time")), by = "trial", all.x = TRUE)
  out <- list()
  for (x in c("GranularityMedian", "GranularitySD", "TestFirstShare")) for (y in c("q", "tok", "time"))
    out[[length(out) + 1]] <- data.frame(x = x, y = y, t(spearman_ci(t[[x]], t[[y]], t$pair, B, seed)))
  do.call(rbind, out)
}

# The cost TSV of one model truncated again at the caps of another scale
# (caps: stage, tok, time, the table of cmd/caps -table): a trial is cut at
# the first stage whose token or time cost reaches its cap, if that comes
# before its own truncation; the stages after it are not observed. For the
# manipulation check, Haiku 5.5's trials (scale 128, DR-132) are compared
# with the other models' at the caps of scale 32 (DR-134).
retruncate <- function(cost, caps) {
  out <- list()
  for (tr in unique(cost$trial)) {
    d <- cost[cost$trial == tr, ]
    tok <- d[d$metric == "tok", ]; tim <- d[d$metric == "time", ]
    m <- merge(merge(tok[, c("stage", "cost", "cens")], tim[, c("stage", "cost")], by = "stage", suffixes = c("_tok", "_time")), caps, by = "stage")
    hit <- m$stage[m$cens == 0 & (m$cost_tok >= m$tok | m$cost_time >= m$time)]
    if (length(hit) > 0) {
      k <- min(hit)
      d <- d[d$stage <= k, ]
      d$cens[d$stage == k] <- 1
      d$completed <- 0
      d$reached <- k
    }
    out[[length(out) + 1]] <- d
  }
  do.call(rbind, out)
}
