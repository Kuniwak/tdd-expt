source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "explore.R"))
failures <- character()
check <- function(ok, what) { ok <- isTRUE(ok); cat(if (ok) "PASS" else "FAIL", what, "\n"); if (!ok) failures <<- c(failures, what) }
near <- function(a, b, tol = 1e-9) isTRUE(all.equal(unname(a), unname(b), tolerance = tol))

# ---- turns and output tokens per stage of a record ----
rec <- tempfile(); dir.create(rec)
writeLines(c(
  '{"Stage":1,"Turn":{"Tokens":{"m":{"Output":10},"n":{"Output":5}}}}',
  '{"Stage":1,"Turn":{"Tokens":{"m":{"Output":20}}}}',
  '{"Stage":2,"Turn":{"Tokens":{}}}'), file.path(rec, "turns.jsonl"))
s <- turn_stats(rec)
check(identical(s$stage, c(1L, 2L)) && identical(s$turns, c(2L, 1L)) && near(s$output, c(35, 0)), "turns and every model's output tokens per stage")

# ---- the manipulation check (DR-131) ----
cost <- data.frame(
  pair = rep(c("1", "1", "2", "2"), each = 3), trial = rep(c("1-T", "1-C", "2-T", "2-C"), each = 3),
  group = rep(c(1, 0, 1, 0), each = 3), stage = rep(1:3, 4), metric = "tok",
  cost = c(1, 2, 3, 1, 4, 4, 2, 2, 2, 1, 1, 8), cens = c(0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1),
  sendbacks = c(0, 1, 3, 0, 2, 2, 0, 0, 0, 0, 5, 9), q = NA, reached = rep(c(3, 3, 3, 3), each = 3), completed = rep(c(1, 1, 1, 0), each = 3))
cost <- rbind(cost, transform(cost, metric = "time", cost = cost * 60))
turns <- data.frame(trial = c("1-T", "1-T", "1-C", "2-C"), stage = c(1, 2, 3, 3), turns = c(9, 2, 4, 6), output = c(100, 10, 30, 20))
d <- difficulty(cost, turns)
check(d$trials == 4 && near(d$completed_share, 0.75) && near(d$truncated_share, 0.25) && d$truncated_stage_median == 3,
      "the shares completed and truncated, and the stage truncated at")
check(near(d$sendbacks_median, 2) && near(d$turns_median, 3) && near(d$output_median, 20) && near(d$time_median_s, 120),
      "the medians over the observed stages from stage 2 on: a truncated stage is left out of every median")

# Haiku 5.5 ran at scale 128; for the comparison between models its trials
# are truncated again at the caps of scale 32 (DR-134).
caps <- data.frame(stage = 1:3, tok = c(10, 10, 3), time = c(1e6, 1e6, 1e6))
rt <- retruncate(cost[cost$trial %in% c("1-T", "2-T"), ], caps)
check(all(rt$cens[rt$trial == "1-T" & rt$stage == 3] == 1) && all(rt$cens[rt$trial == "1-T" & rt$stage < 3] == 0) &&
      all(rt$completed[rt$trial == "1-T"] == 0) && all(rt$reached[rt$trial == "1-T"] == 3),
      "a trial reaching a cap of the lower scale is truncated there; its later stages are not observed")
check(all(rt$cens[rt$trial == "2-T"] == 0) && all(rt$completed[rt$trial == "2-T"] == 1), "a trial under every cap is unchanged")

# ---- P9: the whole-code stages against the others (DR-133) ----
p <- data.frame()
for (pr in c("1", "2", "3")) for (k in 4:43) for (g in c(1, 0)) {
  base <- 10 * k
  v <- if (g == 1 && k >= 42) base * exp(1) else base
  p <- rbind(p, data.frame(pair = pr, trial = paste0(pr, if (g == 1) "-T" else "-C"), group = g, stage = k, metric = "tok", cost = v, cens = 0))
}
r <- p9(p, "tok", B = 50)
check(r$n == 3 && near(r$median, 1), "P9 is the log ratio at stages 42 and 43 above that of the other stages")
p$cens[p$stage == 43 & p$group == 0] <- 1
check(near(p9(p, "tok", B = 50)$median, 1), "a truncated stage is left out")

# ---- P10 and P14: correlations over trials (DR-133) ----
trials <- data.frame(pair = rep(as.character(1:6), each = 2), trial = paste0(rep(as.character(1:6), each = 2), c("-T", "-C")),
                     group = rep(c(1, 0), 6), TestFirstShare = c(0.9, 0.1, 0.8, 0.2, 0.7, 0.1, 0.6, 0.0, 0.5, 0.3, 0.4, 0.2),
                     GranularityMedian = 1:12, GranularitySD = 12:1)
qc <- data.frame(pair = rep(as.character(1:6), each = 2), trial = trials$trial, group = trials$group, stage = 4, metric = "tok",
                 cost = exp(1:12), cens = 0, q = c(0.01, 0.5, 0.02, 0.5, 0.03, 0.5, 0.04, 0.5, 0.05, 0.5, 0.06, 0.5))
r10 <- p10(trials, qc, B = 50)
check(r10$n == 6 && near(r10$rho, -1), "P10: in the T group only, more test-first with less disagreement gives rho -1")
pp <- p10_points(trials, qc)
check(nrow(pp) == 6 && near(pp$q[pp$pair == "1"], 0.01), "P10: the points of the scatter plot are the T trials")
f10 <- tempfile(fileext = ".pdf"); plot_p10(trials, qc, f10)
check(file.exists(f10) && file.size(f10) > 1000, "P10: the scatter plot is drawn")
r14 <- p14(trials, rbind(qc, transform(qc, metric = "time")), B = 50)
g <- r14[r14$x == "GranularityMedian" & r14$y == "tok", ]
check(g$n == 12 && near(g$rho, 1), "P14: the granularity against the mean log cost over both groups")
check(nrow(r14) == 9, "three measures of the process against three outcomes")

if (length(failures) > 0) quit(status = 1)
cat("all checks passed\n")
