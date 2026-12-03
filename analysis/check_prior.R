source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "prior.R"))
failures <- character()
check <- function(ok, what) { ok <- isTRUE(ok); cat(if (ok) "PASS" else "FAIL", what, "\n"); if (!ok) failures <<- c(failures, what) }
near <- function(a, b, tol = 1e-12) isTRUE(all.equal(a, b, tolerance = tol))

# ---- reading one trial record ----
rec <- tempfile(); dir.create(rec)
writeLines(c(
  "stage\tdecided\twrong\tq\tnew_decided\tnew_wrong\tq_new\told_decided\told_wrong\tq_old\tinvalid_decided\tinvalid_wrong\tq_invalid\ttimed_out\tuncallable\tload_error",
  "4\t400\t8\t0.02\t100\t6\t0.06\t200\t2\t0.01\t100\t0\t0\t0\t0\t0",
  "5\t0\t0\tNA\t0\t0\tNA\t0\t0\tNA\t0\t0\tNA\t0\t0\t1"), file.path(rec, "stage-end.tsv"))
writeLines(c("stage\tce_new\tce_old\tce_invalid\tce_uncallable", "4\t2\t1\t0\t0", "6\t1\t0\t0\t0"), file.path(rec, "counterexamples.tsv"))
writeLines(c(
  '{"stage":4,"status":"measured","statements_covered":9,"statements_total":10,"branches_covered":3,"branches_total":4,"coverage_observed":true,"expect_agreed":3,"expect_judged":4}',
  '{"stage":5,"status":"none","test_files":0}',
  '{"stage":6,"status":"unrunnable","test_files":2}',
  '{"stage":7,"status":"measured","statements_covered":0,"statements_total":10,"branches_covered":0,"branches_total":4,"coverage_observed":false,"expect_agreed":0,"expect_judged":0}'),
  file.path(rec, "subject-tests.jsonl"))
writeLines(c("stage\tsent\tcandidates\texact\tnormalized", "4\t3\t2\t0\t1", "5\t3\t2\t1\t1"), file.path(rec, "overfit.tsv"))
r <- read_prior_trial(rec)
check(identical(r$stage, 4:7), "the stages of every file, in order")
check(near(r$q[1], 0.02) && near(r$q_new[1], 0.06) && near(r$q_old[1], 0.01) && is.na(r$q[2]), "q_r(k) by class, NA when the copy did not load")
check(r$ce_old[1] == 1 && r$ce_new[3] == 1 && r$ce_new[2] == 0 && r$ce_old[4] == 0, "counterexamples per stage, 0 where none was sent")
check(near(r$cov_stmt[1], 0.9) && near(r$cov_branch[1], 0.75) && near(r$expect[1], 0.75), "coverage and expectation rates")
check(is.na(r$cov_stmt[2]) && r$cov_stmt0[2] == 0 && r$cov_branch0[2] == 0 && is.na(r$expect[2]), "no tests: excluded, or 0 when counted (G64)")
check(is.na(r$cov_stmt[3]) && is.na(r$cov_stmt0[3]), "tests npm test cannot run: NA either way")
check(is.na(r$cov_branch[4]) && is.na(r$cov_branch0[4]) && is.na(r$expect[4]), "coverage not observed and no judged call: NA")
check(r$overfit_norm[1] == 1 && r$overfit_exact[2] == 1 && is.na(r$overfit_norm[3]), "overfit counts by stage")
r0 <- read_prior_trial(tempfile())
check(nrow(r0) == 0, "a record without any file has no rows")

# ---- a runs directory of synthetic pairs ----
# Pair 1: T has fewer wrong answers on old inputs and covers more; pair 2
# the other way; pair 3 has a C trial without tests.
runs <- tempfile()
write_trial <- function(pair, g, stages, q_old, cov, tests = TRUE, norm = 0) {
  dir <- file.path(runs, paste0("pair", pair), "attempt1", g); dir.create(dir, recursive = TRUE)
  se <- data.frame(stage = stages, decided = 400, wrong = round(400 * q_old), q = q_old, new_decided = 100, new_wrong = 0, q_new = 0,
                   old_decided = 200, old_wrong = round(200 * q_old), q_old = q_old, invalid_decided = 100, invalid_wrong = 0, q_invalid = 0,
                   timed_out = 0, uncallable = 0, load_error = 0)
  write.table(se, file.path(dir, "stage-end.tsv"), sep = "\t", quote = FALSE, row.names = FALSE)
  writeLines(c("stage\tce_new\tce_old\tce_invalid\tce_uncallable", paste(stages[1], 1, 1, 0, 0, sep = "\t")), file.path(dir, "counterexamples.tsv"))
  lines <- if (tests) sprintf('{"stage":%d,"status":"measured","statements_covered":%d,"statements_total":100,"branches_covered":%d,"branches_total":100,"coverage_observed":true,"expect_agreed":9,"expect_judged":10}',
                              stages, round(100 * cov), round(100 * cov)) else sprintf('{"stage":%d,"status":"none","test_files":0}', stages)
  writeLines(lines, file.path(dir, "subject-tests.jsonl"))
  writeLines(c("stage\tsent\tcandidates\texact\tnormalized", paste(stages, 2, 2, 0, norm, sep = "\t")), file.path(dir, "overfit.tsv"))
}
write_trial(1, "T", 1:20, 0.01, 0.9)
write_trial(1, "C", 1:20, 0.05, 0.5)
write_trial(2, "T", 1:19, 0.04, 0.6)
write_trial(2, "C", 1:20, 0.02, 0.8)
write_trial(3, "T", 1:20, 0.00, 0.7, norm = 1)
write_trial(3, "C", 1:20, 0.03, 0, tests = FALSE)
writeLines(c("1 a attempt1", "2 b attempt1", "3 a attempt1"), file.path(runs, "done.txt"))
d <- read_prior(runs)
check(nrow(d) == 119 && setequal(unique(d$trial), c("1-T", "1-C", "2-T", "2-C", "3-T", "3-C")), "every trial and stage of the accepted pairs")
check(all(d$group[d$trial == "1-T"] == 1) && all(d$group[d$trial == "1-C"] == 0), "group 1 is T")

sd <- stage_diffs(d, prior_kinds)
pd <- point_diffs(sd, c(19))
s <- design_summary(pd, B = 200, kinds = prior_kinds)
row <- function(m, p) s[s$metric == m & s$point == p, ]
check(near(row("q_old", "last")$median, -0.03) && row("q_old", "last")$n == 3, "q_old: median of T - C at the last common stage (-0.04, 0.02, -0.03)")
check(row("cov_stmt", "M19")$n == 2 && near(row("cov_stmt", "M19")$median, 0.1), "coverage excluding no tests: two pairs (0.4, -0.2)")
check(row("cov_stmt0", "M19")$n == 3 && near(row("cov_stmt0", "M19")$median, 0.4), "coverage counting no tests as 0: three pairs (0.4, -0.2, 0.7)")
check(row("overfit_norm", "last")$median == 0 && max(pd$diff[pd$metric == "overfit_norm"], na.rm = TRUE) == log(2), "overfit counts as log((T + 1) / (C + 1))")
check(all(row("q_old", "last")$lo <= row("q_old", "last")$median), "an interval around the median")

g <- group_summary(d, c(19))
check(all(c("group", "metric", "point", "n", "median", "q1", "q3") %in% names(g)), "group summary columns")
check(g$n[g$group == "C" & g$metric == "cov_stmt" & g$point == "last"] == 2 && g$n[g$group == "C" & g$metric == "cov_stmt0" & g$point == "last"] == 3,
      "the C trial without tests is excluded or counted as 0")
check(near(g$median[g$group == "T" & g$metric == "q_old" & g$point == "M19"], 0.01), "group median at a milestone (0.01, 0.04, 0)")
gp <- group_summary(pool(d), c(19))
check(all(gp$group == "all") && gp$n[gp$metric == "q" & gp$point == "last"] == 6, "pooled: no group labels")

# ---- the scatter of DR-103 for these metrics ----
cost <- do.call(rbind, lapply(unique(d$trial), function(tr) {
  st <- d$stage[d$trial == tr]
  rbind(data.frame(pair = sub("-.*", "", tr), trial = tr, metric = "tok", stage = st, cost = st * 0.5, cens = 0),
        data.frame(pair = sub("-.*", "", tr), trial = tr, metric = "time", stage = st, cost = st * 60, cens = 0))
}))
sc <- scatter_data(d, cost, "cov_stmt", "tok")
check(nrow(sc) == 99 && all(!is.na(sc$y)) && near(sc$x[sc$trial == "1-T" & sc$stage == 4], 2), "stage points with their stage cost")
tl <- trial_scatter_data(d, cost, "cov_stmt", "tok")
check(nrow(tl) == 5 && near(tl$x[tl$trial == "1-T"], sum((1:20) * 0.5)) && near(tl$y[tl$trial == "1-T"], 0.9), "trial points: cumulative cost and mean metric")
pdf_file <- tempfile(fileext = ".pdf")
plot_prior(d, cost, pdf_file)
check(file.exists(pdf_file) && file.size(pdf_file) > 1000, "the figures are drawn")
plot_prior(pool(d), cost, pdf_file)
check(file.exists(pdf_file), "the pooled figures are drawn")

# ---- blinded codings (metrics 3 and 8) ----
coding <- tempfile(); dir.create(coding)
writeLines(c("id\trecord\tstage", paste0("s0001\t", runs, "/pair1/attempt1/T\t19"), paste0("s0002\t", runs, "/pair1/attempt1/C\t19"),
             paste0("s0003\t", runs, "/pair2/attempt1/T\t19"), paste0("s0004\t", runs, "/pair1/attempt1/T\t20")), file.path(coding, "key.tsv"))
writeLines(c("id\tcategory\tconfidence\treason", "s0001\taaa\thigh\tx", "s0002\tmixed\tlow\ty", "s0003\taaa\tmedium\tz", "s0004\tunclassified\t\terr"), file.path(coding, "codes.tsv"))
codes <- read_codes(coding)
check(nrow(codes) == 4 && identical(codes$group[order(codes$id)], c("T", "C", "T", "T")) && codes$pair[codes$id == "s0003"] == "2", "codes joined with the key: pair and group")
ct <- code_table(codes)
check(ct$n[ct$group == "T" & ct$point == "M19" & ct$category == "aaa"] == 2 && ct$n[ct$point == "last" & ct$category == "unclassified"] == 1, "counts by group, time point and category")
check(sum(ct$n[ct$point == "last"]) == 3 && ct$n[ct$point == "last" & ct$group == "C" & ct$category == "mixed"] == 1,
      "the last row counts every trial once, at its last coded stage, milestone or not (G167)")
check(sum(ct$n[ct$point == "M19"]) == 3, "a milestone row still counts every item coded there")
cp <- code_pairs(codes)
check(nrow(cp) == 1 && cp$T == "aaa" && cp$C == "mixed" && cp$n == 1, "T and C categories of a pair at the same stage")
check(all(code_table(codes, pooled = TRUE)$group == "all"), "pooled code table")

if (length(failures) > 0) stop(length(failures), " checks failed")
cat("all checks passed\n")
