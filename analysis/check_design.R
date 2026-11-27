source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "design.R"))
failures <- character()
check <- function(ok, what) { ok <- isTRUE(ok); cat(if (ok) "PASS" else "FAIL", what, "\n"); if (!ok) failures <<- c(failures, what) }
near <- function(a, b, tol = 1e-12) isTRUE(all.equal(a, b, tolerance = tol))

# ---- within-pair differences (assumption G49) ----
check(near(pair_diff(51, 7, "ratio"), log(51 / 7)), "ratio: log(T / C)")
check(is.na(pair_diff(0, 7, "ratio")), "ratio: NA when a value is 0")
check(near(pair_diff(0, 3, "count"), log(1 / 4)) && near(pair_diff(0, 0, "count"), 0), "count: log((T + 1) / (C + 1)), 0 for two zeros")
check(near(pair_diff(0.2, 0.5, "diff"), -0.3) && near(pair_diff(-2, 3, "diff"), -5), "diff: T - C, negative values allowed")
check(is.na(pair_diff(NA, 1, "diff")) && is.na(pair_diff(1, NA, "count")), "NA on either side gives NA")
check(identical(sum(is.na(pair_diff(c(1, NA, 3), c(1, 1, 0), "ratio"))), 2L), "vectorized, with NA where undefined")
check(metric_kinds[["ReworkWithin"]] == "diff" && "ReworkWithin_mean" %in% names(all_kinds) && metric_kinds[["BranchSwitches"]] == "count",
      "the rework within a stage is a share with a stage mean; its note a count")
check(all(names(metric_kinds) %in% names(all_kinds)) && all(paste0(change_metrics, "_mean") %in% names(all_kinds)), "every metric and stage mean has a kind")

# ---- stage means of the change metrics (audit 8) ----
d <- with_means(data.frame(stage = c(3, 1, 2, 4), Rework = c(0.3, NA, 0.1, NA), TouchedFiles = c(2, 5, 1, 3)))
check(identical(d$stage, c(1, 2, 3, 4)), "stage means sort by stage")
check(is.na(d$Rework_mean[1]) && near(d$Rework_mean[3], 0.2) && near(d$Rework_mean[4], 0.2), "the mean over stages 2..k drops NA")
check(near(d$TouchedFiles_mean[2], 1) && near(d$TouchedFiles_mean[4], 2), "stage 1 is left out of the mean")

# ---- reading a trial record: design.tsv plus F5 ----
rec <- tempfile(); dir.create(rec)
writeLines(c("stage\tSLOC\tMcCabeSum", "4\t10\t3", "5\t12\tNA"), file.path(rec, "design.tsv"))
writeLines(c(
  '{"stage":4,"branches_covered":1,"branches_total":4,"coverage_observed":true,"quality_agreed":1,"quality_judged":2}',
  '{"stage":4,"branches_covered":3,"branches_total":4,"coverage_observed":true,"quality_agreed":9,"quality_judged":10,"fragile_broken":1,"fragile_passing":5}',
  '{"stage":5,"branches_covered":0,"branches_total":0,"coverage_observed":false,"quality_judged":0}'), file.path(rec, "testability.jsonl"))
r <- read_trial(rec)
check(identical(r$stage, c(4L, 5L)) && r$SLOC[2] == 12 && is.na(r$McCabeSum[2]), "design.tsv rows and NA")
check(r$Coverage[1] == 0.75 && r$Quality[1] == 0.9 && r$Fragility[1] == 0.2, "F5 rates from the last line of a stage")
check(is.na(r$Coverage[2]) && is.na(r$Quality[2]) && is.na(r$Fragility[2]), "F5 is NA without a measurement or denominator")
# G9 as DR-107 revised it: the fixed agent's cost goes next to the rates.
writeLines('{"stage":4,"branches_covered":3,"branches_total":4,"coverage_observed":true,"reported_cost":2.5,"agent_wall_s":1800,"limit_hit":"budget"}', file.path(rec, "testability.jsonl"))
r <- read_trial(rec)
check(r$FixedAgentCost[1] == 2.5 && r$FixedAgentWall[1] == 0.5 && r$LimitHit[1] == 1 && is.na(r$FixedAgentCost[2]), "the fixed agent's cost, hours and limit stop")
writeLines('{"stage":4,"reported_cost":1,"agent_wall_s":60,"limit_hit":""}', file.path(rec, "testability.jsonl"))
check(read_trial(rec)$LimitHit[1] == 0, "no limit stop is 0")
unlink(file.path(rec, "testability.jsonl"))
check(all(is.na(read_trial(rec)$Coverage)), "F5 is NA without testability.jsonl")

# DR-128: the sensitivity analysis reads testability-precondition.jsonl for
# a record whose primary measurement failed (testability-error.txt), and the
# primary rows for every other record; the primary reading is unchanged.
writeLines("pair 1 attempt1: oracle of dialect 3: oracle: server error", file.path(rec, "testability-error.txt"))
writeLines('{"stage":4,"branches_covered":1,"branches_total":2,"coverage_observed":true,"quality_agreed":3,"quality_judged":4,"oracle_skipped":5}', file.path(rec, "testability-precondition.jsonl"))
check(all(is.na(read_trial(rec)$Coverage)), "the primary reading leaves a failed record missing (G118)")
r <- read_trial(rec, f5 = "precondition")
check(r$Coverage[1] == 0.5 && r$Quality[1] == 0.75 && r$OracleSkipped[1] == 5, "the sensitivity analysis reads the precondition rows of a failed record")
unlink(file.path(rec, "testability-error.txt"))
writeLines('{"stage":4,"branches_covered":3,"branches_total":4,"coverage_observed":true}', file.path(rec, "testability.jsonl"))
r <- read_trial(rec, f5 = "precondition")
check(r$Coverage[1] == 0.75 && r$OracleSkipped[1] == 0, "a record measured by the primary rule keeps its primary rows, with no input skipped")
unlink(file.path(rec, c("testability.jsonl", "testability-precondition.jsonl")))
sk <- f5_skipped(data.frame(trial = c("1-T", "1-T", "1-C", "2-T"), OracleSkipped = c(5L, 2L, 0L, NA)))
check(sk$skipped == 7 && sk$points == 3 && sk$trials_with_skips == 1, "the inputs left out are counted over both groups (DR-128)")

# ---- a runs directory of synthetic pairs ----
# Pair 1 (type a): T is the recursive-descent shape, C one function whose
# largest McCabe grows; both complete stages 1..30. Pair 2 (type b): T stops
# at stage 20 (truncated), C completes 1..30. Pair 3: T and C equal.
runs <- tempfile()
write_trial <- function(pair, g, stages, sloc, mmax, named, rework) {
  dir <- file.path(runs, paste0("pair", pair), "attempt1", g); dir.create(dir, recursive = TRUE)
  d <- data.frame(stage = stages, SLOC = sloc, McCabeMax = mmax, NamedFunctions = named, Rework = rework)
  write.table(d, file.path(dir, "design.tsv"), sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")
}
s30 <- 1:30; s20 <- 1:20
write_trial(1, "T", s30, 10 * s30, rep(7, 30), s30, c(NA, rep(0.02, 29)))
write_trial(1, "C", s30, 5 * s30, 2 * s30, rep(1, 30), c(NA, rep(0.10, 29)))
write_trial(2, "T", s20, 8 * s20, rep(5, 20), s20, c(NA, rep(0.03, 19)))
write_trial(2, "C", s30, 6 * s30, s30, rep(0, 30), c(NA, rep(0.05, 29)))
write_trial(3, "T", s30, 4 * s30, rep(3, 30), rep(2, 30), c(NA, rep(0.04, 29)))
write_trial(3, "C", s30, 4 * s30, rep(3, 30), rep(2, 30), c(NA, rep(0.04, 29)))
writeLines(c("1 a attempt1", "2 b attempt1", "3 c attempt1"), file.path(runs, "done.txt"))
design <- read_design(runs)
check(nrow(design) == 30 * 5 + 20 && setequal(unique(design$trial), c("1-T", "1-C", "2-T", "2-C", "3-T", "3-C")), "read_design stacks the trials of done.txt")
check(identical(sort(unique(design$group[design$trial == "1-T"])), 1L) && identical(unique(design$type[design$pair == "2"]), "b"), "group and type come from the record")

sd <- stage_diffs(design)
check(max(sd$stage[sd$pair == "2"]) == 20 && max(sd$stage[sd$pair == "1"]) == 30, "differences only at stages both completed")
x <- sd[sd$pair == "1" & sd$stage == 30, ]
check(near(x$diff[x$metric == "McCabeMax"], log(7 / 60)) && x$T[x$metric == "McCabeMax"] == 7 && x$C[x$metric == "McCabeMax"] == 60,
      "the raw values stay next to the difference (7 against 60)")
check(near(x$diff[x$metric == "NamedFunctions"], log(31 / 2)), "count difference of named functions")
check(near(x$diff[x$metric == "Rework_mean"], 0.02 - 0.10), "stage mean of rework")

pd <- point_diffs(sd)
check(setequal(unique(pd$point), c("M19", "M28", "last")), "time points: last and the milestones both reached")
check(identical(unique(pd$stage[pd$point == "last" & pd$pair == "2"]), 20L) && !any(pd$pair == "2" & pd$point == "M28"),
      "a pair that stopped early has its own last stage and no later milestone")

early <- point_diffs(sd[sd$stage <= 10, ])
check(identical(unique(early$point), "last") && all(early$stage == 10), "before any milestone only the last stage is a time point")

summ <- design_summary(pd, B = 200)
r <- summ[summ$metric == "McCabeMax" & summ$point == "M19", ]
check(r$n == 3 && near(r$median, log(5 / 19)), "median over pairs at a milestone")
check(r$lo <= r$median && r$median <= r$hi, "the interval holds the median")
r <- summ[summ$metric == "SLOC" & summ$point == "M28", ]
check(r$n == 2, "a milestone counts only the pairs that reached it")
check(identical(summ$point[summ$metric == "SLOC"][1], "last"), "the last stage comes first")
check(all(median_interval(rep(0.5, 6), B = 50)[c("median", "lo", "hi")] == 0.5), "equal differences give a degenerate interval")
check(median_interval(c(NA, NA), B = 10)[["n"]] == 0, "no pairs: n = 0 and NA")

pdf_file <- tempfile(fileext = ".pdf")
plot_design(sd, pd, summ, pdf_file)
check(file.exists(pdf_file) && file.size(pdf_file) > 1000, "the figures are drawn")

# ---- F5 against the fixed agent's cost (G9 as DR-107 revised it) ----
f5 <- data.frame(pair = c("1", "1", "2", "2"), group = c(1L, 0L, 1L, 0L), trial = c("1-T", "1-C", "2-T", "2-C"), stage = 19L,
                 Coverage = c(0.9, 0.6, NA, 0.5), Quality = c(0.8, 0.7, 0.9, 0.9), FixedAgentCost = c(2, 4, 3, 3),
                 FixedAgentWall = c(1, 2, 1, 1), LimitHit = c(0L, 1L, 0L, 0L))
lim <- f5_limit_hits(f5)
check(lim$measured == 4 && lim$hit == 1, "the stops at the fixed agent's limits are counted")
pts <- f5_points(f5)
check(nrow(pts) == 7 && !any(pts$trial == "2-T" & pts$axis == "Coverage") && setequal(unique(pts$axis), c("Coverage", "Quality")),
      "scatter points: one per trial, axis and stage with both values")
f5_pdf <- tempfile(fileext = ".pdf")
plot_f5(f5, f5_pdf)
check(file.exists(f5_pdf) && file.size(f5_pdf) > 1000, "the F5 scatter is drawn")
check(metric_kinds[["FixedAgentCost"]] == "ratio" && metric_kinds[["FixedAgentWall"]] == "ratio", "the fixed agent's cost differs as a log ratio")

# ---- 2.8: prediction of the cost of the next five stages ----
# 20 pairs, stages 1..43; a metric z with a true standardized effect of 0.4
# on the mean log cost of the next five stages, and a noise metric. Trial
# 1-T is truncated at stage 30.
set.seed(3)
sim_design <- list(); sim_cost <- list()
for (p in 1:20) for (g in 0:1) {
  trial <- paste0(p, "-", if (g == 1) "T" else "C")
  z <- cumsum(rnorm(43, 0, 0.3)) + rnorm(1)
  noise <- rnorm(43)
  last <- if (trial == "1-T") 30 else 43
  # The cost of stage j depends on z at j - 1, so the next five stages carry
  # the mean of z over the window; the coefficient on standardized z of k is
  # about 0.4 * sd(z).
  logc <- 1 + 0.02 * (1:43) + 0.1 * g + 0.4 * c(0, z[-43]) + rnorm(43, 0, 0.3) + rnorm(1, 0, 0.2)
  st <- 1:last
  sim_design[[trial]] <- data.frame(pair = as.character(p), type = "a", group = g, trial = trial, stage = st,
                                    McCabeMaxShare = z[st], Rework = noise[st])
  sim_cost[[trial]] <- data.frame(pair = as.character(p), trial = trial, group = g, type = "a", stage = st,
                                  metric = "tok", cost = exp(logc[st]), cens = as.integer(trial == "1-T" & st == 30))
}
sim_design <- do.call(rbind, sim_design); sim_cost <- do.call(rbind, sim_cost)
sim_cost <- rbind(sim_cost, transform(sim_cost, metric = "time"))

pdat <- prediction_data(sim_design, sim_cost, "McCabeMaxShare", "tok")
check(min(pdat$stage) == 4 && max(pdat$stage) == 38, "stages k = 4..n - 5")
check(near(mean(pdat$x), 0) && near(sd(pdat$x), 1), "the predictor is standardized")
w <- pdat[pdat$trial == "1-T" & pdat$stage == 27, ]
check(nrow(w) == 1 && !w$complete, "a window reaching the truncated stage is kept but not complete")
check(!any(pdat$trial == "1-T" & pdat$stage > 29), "no window without an observed stage after k")
w <- pdat[pdat$trial == "2-C" & pdat$stage == 10, ]
check(near(w$y, mean(log(sim_cost$cost[sim_cost$trial == "2-C" & sim_cost$metric == "tok" & sim_cost$stage %in% 11:15]))), "y is the mean log cost of k+1..k+5")
zcost <- sim_cost
zcost$cost[zcost$trial == "1-T" & zcost$stage == 30 & zcost$metric == "tok"] <- 0
zdat <- prediction_data(sim_design, zcost, "McCabeMaxShare", "tok")
w <- zdat[zdat$trial == "1-T" & zdat$stage == 27, ]
check(all(is.finite(zdat$y)) && nrow(w) == 1 && !w$complete &&
        near(w$y, mean(log(sim_cost$cost[sim_cost$trial == "1-T" & sim_cost$metric == "tok" & sim_cost$stage %in% 28:29]))),
      "a stage truncated at a cost of 0 is not observed in the window (G141)")
check(near(predictor_value(0, "count"), 0) && is.na(predictor_value(0, "ratio")) && predictor_value(-1, "diff") == -1, "predictor transforms by kind")

tab <- prediction_table(sim_design, sim_cost, metrics = c("McCabeMaxShare", "Rework"), B = 30)
prim <- tab[tab$fit == "primary" & tab$cost == "tok", ]
check(identical(prim$metric[1], "McCabeMaxShare"), "the metric with the larger coefficient ranks first")
true_coef <- 0.4 * sd(sim_design$McCabeMaxShare[sim_design$stage %in% 4:38])
e <- prim[prim$metric == "McCabeMaxShare", ]
check(e$estimate > 0.5 * true_coef && e$estimate < 1.5 * true_coef, sprintf("the coefficient is near the truth (%.2f vs %.2f)", e$estimate, true_coef))
check(e$lo < e$estimate && e$estimate < e$hi, "the bootstrap interval holds the estimate")
n <- prim[prim$metric == "Rework", ]
check(n$lo < 0 && n$hi > 0, "the noise metric's interval holds 0")
check(setequal(unique(tab$fit), c("primary", "complete", "adjusted")) && setequal(unique(tab$cost), c("tok", "time")), "three fits for both costs")
check(tab$rows[tab$fit == "complete" & tab$cost == "tok" & tab$metric == "Rework"] < tab$rows[tab$fit == "primary" & tab$cost == "tok" & tab$metric == "Rework"],
      "the complete-window fit drops the windows that reach a truncation")
check(is.na(prediction_coef(data.frame(pair = "1", x = c(0, 0, 0), y = c(1, 2, 3), stage = 4, group = 0, now = 0))), "an unfittable model gives NA")

if (length(failures) > 0) quit(status = 1)
cat("all checks passed\n")
