source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "compliance.R"))
failures <- character()
check <- function(ok, what) { ok <- isTRUE(ok); cat(if (ok) "PASS" else "FAIL", what, "\n"); if (!ok) failures <<- c(failures, what) }
near <- function(a, b, tol = 1e-12) isTRUE(all.equal(a, b, tolerance = tol))

# ---- synthetic compliance-secondary.json files (the shape harness/cmd/compliance writes) ----
runs <- tempfile()
kinds_json <- function(tf, de, tl, nt, ni) sprintf('"test_first":%d,"deemed":%d,"test_last":%d,"no_test":%d,"no_implementation":%d', tf, de, tl, nt, ni)
rates_json <- function(tf, de, tl, nt, ni) {
  n <- tf + de + tl + nt
  r <- function(x) if (n == 0) "null" else format(x / n, digits = 17)
  sprintf('{%s,"judged":%d,"rho_plus":%s,"rho_minus":%s}', kinds_json(tf, de, tl, nt, ni), n, r(tf + de), r(tf))
}
stage_json <- function(k, tf, de, tl, nt, ni) sub("^\\{", sprintf('{"stage":%d,', k), rates_json(tf, de, tl, nt, ni))
write_trial <- function(pair, g, stages, before, after, gran, ref, ref_stages) {
  dir <- file.path(runs, paste0("pair", pair), "attempt1", g); dir.create(dir, recursive = TRUE)
  tot <- Reduce(`+`, lapply(stages, function(s) s[-1]))
  json <- sprintf('{"kinds":{%s},"by_stage":[%s],"compaction":{"turns":[],"consistent":true,"before":%s,"after":%s},"granularity":%s,"refactoring":%s}',
    do.call(kinds_json, as.list(tot)),
    paste(vapply(stages, function(s) do.call(stage_json, as.list(s)), ""), collapse = ","),
    before, after, gran, sub("\\}$", sprintf(',"by_stage":[%s]}', ref_stages), ref))
  writeLines(json, file.path(dir, "compliance-secondary.json"))
  writeLines('{"rho_plus":0,"rho_minus":0}', file.path(dir, "compliance.json"))
}
gran <- function(med, sd, ep, tr, cr, un) sprintf('{"test_runs":%d,"check_runs":%d,"episodes":%d,"unverified_edits":%d,"median_edits":%s,"sd_edits":%s}', tr, cr, ep, un, med, sd)
ref <- function(be, j, p) sprintf('{"body_edits":%d,"judged":%d,"preserving":%d,"share":%s}', be, j, p, if (j == 0) "null" else format(p / j, digits = 17))
refs <- function(...) { x <- list(...); paste(vapply(x, function(s) sub("^\\{", sprintf('{"stage":%d,', s[1]), ref(s[2], s[3], s[4])), ""), collapse = ",") }

# Pair 1: T test-first throughout, small episodes, many preserving edits;
# C mostly test-last or no test, large episodes. T compacts once.
write_trial(1, "T", list(c(1, 2, 0, 0, 0, 0), c(2, 1, 1, 0, 0, 0), c(19, 2, 0, 0, 0, 1)),
  rates_json(3, 1, 0, 0, 0), rates_json(2, 0, 0, 0, 1), gran("2", "1", 10, 12, 0, 1), ref(20, 18, 9), refs(c(1, 5, 4, 1), c(2, 15, 14, 8)))
write_trial(1, "C", list(c(1, 0, 0, 1, 1, 0), c(2, 0, 1, 0, 1, 0), c(19, 1, 0, 1, 0, 0)),
  rates_json(1, 1, 2, 2, 0), "null", gran("6", "3", 4, 2, 3, 5), ref(10, 10, 1), refs(c(1, 4, 4, 0), c(2, 6, 6, 1)))
# Pair 2: C truncated at stage 2; a stage of T without judged events.
write_trial(2, "T", list(c(1, 1, 0, 0, 0, 0), c(2, 0, 0, 0, 0, 2), c(3, 1, 0, 0, 0, 0)),
  rates_json(2, 0, 0, 0, 2), "null", gran("3", "null", 1, 1, 0, 0), ref(3, 0, 0), refs(c(1, 3, 0, 0)))
write_trial(2, "C", list(c(1, 0, 0, 0, 1, 0), c(2, 0, 0, 1, 0, 0)),
  rates_json(0, 0, 1, 1, 0), "null", gran("null", "null", 0, 0, 0, 2), ref(2, 2, 2), refs(c(1, 1, 1, 1), c(2, 1, 1, 1)))
# Pair 3: T and C equal.
for (g in c("T", "C")) write_trial(3, g, list(c(1, 1, 0, 1, 0, 0)), rates_json(1, 0, 1, 0, 0), "null", gran("2", "0", 2, 2, 0, 0), ref(4, 4, 2), refs(c(1, 4, 4, 2)))
writeLines(c("1 a attempt1", "2 b attempt1", "3 c attempt1"), file.path(runs, "done.txt"))

# ---- reading ----
d <- read_compliance(runs)
tr <- d$trials
check(nrow(tr) == 6 && setequal(tr$trial, c("1-T", "1-C", "2-T", "2-C", "3-T", "3-C")), "a row per trial of done.txt")
t1 <- tr[tr$trial == "1-T", ]; c1 <- tr[tr$trial == "1-C", ]
check(near(t1$TestFirstShare, 5 / 6) && near(t1$DeemedShare, 1 / 6) && t1$TestLastShare == 0, "metric 4 shares over judged events")
check(near(c1$TestLastShare + c1$NoTestShare + c1$TestFirstShare + c1$DeemedShare, 1), "the four shares sum to 1")
check(near(t1$RhoPlusChange, 1 - 1) && near(t1$RhoMinusChange, 2 / 2 - 3 / 4), "metric 5: after minus before the compaction")
check(is.na(c1$RhoPlusChange), "no compaction: no change")
check(all(c("NoImplementation") %in% names(t1)) && !is.na(t1$NoImplementation) && trial_kinds[["NoImplementation"]] == "count",
      "metric 4: the events without an implementation point are counted")
check(t1$GranularityMedian == 2 && t1$GranularitySD == 1 && t1$Episodes == 10 && c1$CheckRuns == 3 && c1$UnverifiedEdits == 5, "metric 6 values")
t2 <- tr[tr$trial == "2-T", ]; c2 <- tr[tr$trial == "2-C", ]
check(is.na(t2$GranularitySD) && is.na(c2$GranularityMedian), "metric 6 NA stays NA")
check(near(t1$RefactorShare, 0.5) && is.na(t2$RefactorShare) && c2$RefactorShare == 1, "metric 7 share, NA without judged edits")
st <- d$stages
s2 <- st[st$trial == "2-T", ]
check(identical(s2$stage, c(1L, 2L, 3L)) && is.na(s2$RhoPlus[2]) && is.na(s2$RefactorShare[1]) && is.na(s2$RefactorShare[2]), "stage rows: NA rates where nothing was judged")
check(near(st$RefactorShare[st$trial == "1-C" & st$stage == 2], 1 / 6), "stage refactoring share from by_stage")
check(near(st$RhoMinus[st$trial == "1-T" & st$stage == 2], 0.5), "stage rho- from by_stage")

# A record whose secondary results failed, and one without the file, give
# NA and are counted (assumption G73).
runs2 <- tempfile()
for (g in c("T", "C")) dir.create(file.path(runs2, "pair9", "attempt1", g), recursive = TRUE)
writeLines('{"error":"pair 9 attempt1: <record>/transcript.jsonl: bad"}', file.path(runs2, "pair9", "attempt1", "T", "compliance-secondary.json"))
writeLines("9 a attempt1", file.path(runs2, "done.txt"))
d2 <- read_compliance(runs2)
check(d2$failed == 2 && nrow(d2$trials) == 2 && all(is.na(d2$trials$TestFirstShare)) && all(is.na(d2$trials$RefactorShare)) && is.null(d2$stages),
      "failed or missing secondary results: NA rows, counted")
check(d$failed == 0, "no failure counted when every record has results")

# ---- the breakdown of formal-plan.md 2.6 added before the freeze (DR-114, G87) ----
# A record with the rates by kind, the whole test runs, and the red windows
# of cmd/replay (replay-summary.json); its partner without them (an older
# compliance-secondary.json and no replay-summary.json).
runs3 <- tempfile()
for (g in c("T", "C")) dir.create(file.path(runs3, "pair5", "attempt1", g), recursive = TRUE)
writeLines(sprintf('{"kinds":{%s},"by_stage":[%s,%s],"by_kind":{"request":%s,"counterexample":%s},"compaction":{"turns":[],"consistent":true,"before":null,"after":null},"granularity":{"test_runs":4,"whole_test_runs":3,"check_runs":0,"episodes":2,"unverified_edits":0,"median_edits":1,"sd_edits":0},"refactoring":{"body_edits":0,"judged":0,"preserving":0,"share":null,"by_stage":[]},"test_first_windows":[["a"],["b"]]}',
  kinds_json(2, 0, 1, 0, 1), stage_json(1, 2, 0, 1, 0, 0), stage_json(2, 0, 0, 0, 0, 1), rates_json(2, 0, 0, 0, 0), rates_json(0, 0, 1, 0, 1)),
  file.path(runs3, "pair5", "attempt1", "T", "compliance-secondary.json"))
writeLines('{"snapshots":3,"imports_typescript":false,"red":{"test_first":2,"observed":2,"red":1,"share":0.5}}', file.path(runs3, "pair5", "attempt1", "T", "replay-summary.json"))
writeLines(sprintf('{"kinds":{%s},"by_stage":[%s],"compaction":{"turns":[],"consistent":true,"before":null,"after":null},"granularity":{"test_runs":0,"check_runs":0,"episodes":0,"unverified_edits":0,"median_edits":null,"sd_edits":null},"refactoring":{"body_edits":0,"judged":0,"preserving":0,"share":null,"by_stage":[]}}',
  kinds_json(0, 0, 0, 1, 0), stage_json(1, 0, 0, 0, 1, 0)), file.path(runs3, "pair5", "attempt1", "C", "compliance-secondary.json"))
writeLines("5 a attempt1", file.path(runs3, "done.txt"))
d3 <- read_compliance(runs3)
t5 <- d3$trials[d3$trials$trial == "5-T", ]; c5 <- d3$trials[d3$trials$trial == "5-C", ]
check(t5$RhoPlusRequest == 1 && t5$RhoMinusRequest == 1 && t5$RhoPlusCounterexample == 0 && t5$RhoMinusCounterexample == 0,
      "test-first rates of the request and the counterexample events")
check(is.na(c5$RhoPlusRequest) && is.na(c5$RhoMinusCounterexample), "no by_kind: NA rates")
check(near(t5$WholeTestRunShare, 3 / 4) && is.na(c5$WholeTestRunShare), "share of the whole test runs; NA without a test run")
check(t5$RedShare == 0.5 && t5$RedUnobserved == 0 && is.na(c5$RedShare) && is.na(c5$RedUnobserved), "red in the window from replay-summary.json; NA without it")
check(t5$UnjudgedStages == 1 && c5$UnjudgedStages == 0, "G63-3: the stages without a judged event are counted")
td3 <- trial_diffs(d3$trials)
check(near(td3$diff[td3$metric == "UnjudgedStages"], log(2 / 1)) && is.na(td3$diff[td3$metric == "RedShare"]), "the new values have within-pair differences")
s3 <- compliance_summary(td3, NULL, B = 50)
check(s3$missing[s3$metric == "RedShare"] == 1 && s3$n[s3$metric == "RedShare"] == 0 && s3$missing[s3$metric == "UnjudgedStages"] == 0,
      "G63-3: the summary gives the pairs left out for a missing value")

# ---- differences ----
td <- trial_diffs(tr)
x <- td[td$pair == "1", ]
check(near(x$diff[x$metric == "TestLastShare"], 0 - 2 / 6) && near(x$diff[x$metric == "GranularityMedian"], log(3 / 7)), "trial diffs: T - C for shares, log((T + 1) / (C + 1)) for counts")
check(all(td$diff[td$pair == "3"] == 0, na.rm = TRUE), "equal trials give 0")
check(is.na(td$diff[td$pair == "2" & td$metric == "GranularityMedian"]), "NA on either side gives NA")
sd <- compliance_stage_diffs(st)
check(max(sd$stage[sd$pair == "2"]) == 2 && max(sd$stage[sd$pair == "1"]) == 19, "stage diffs only at stages both trials have")
pd <- compliance_points(sd)
check(all(c("last", "M19") %in% pd$point[pd$pair == "1"]) && !("M19" %in% pd$point[pd$pair == "2"]), "time points: last and milestones")
check(all(pd$stage[pd$pair == "2" & pd$point == "last"] == 2), "last is the last common stage")

# ---- summary and figures ----
summary <- compliance_summary(td, pd, B = 200)
r <- summary[summary$metric == "TestLastShare" & summary$point == "trial", ]
check(nrow(r) == 1 && r$n == 3 && r$lo <= r$median && r$median <= r$hi && r$kind == "diff", "summary: n, median inside the interval")
check(summary$n[summary$metric == "RhoPlusChange" & summary$point == "trial"] == 0, "no pair with a compaction on both sides: n = 0")
check(summary$level[1] == "trial" && "stage" %in% summary$level, "trial-level rows first, then stage-level")
f <- tempfile(fileext = ".pdf")
plot_compliance(td, sd, pd, summary, f)
check(file.exists(f) && file.size(f) > 0, "figures are written")

if (length(failures) > 0) { cat(length(failures), "failure(s)\n"); quit(status = 1) }
cat("all checks passed\n")
