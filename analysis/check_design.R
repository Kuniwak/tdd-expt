source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "design.R"))
failures <- character()
check <- function(ok, what) { cat(if (ok) "PASS" else "FAIL", what, "\n"); if (!ok) failures <<- c(failures, what) }

row <- function(stage, ...) { r <- data.frame(stage = stage); v <- list(...); for (n in names(v)) r[[n]] <- v[[n]]; r }
# F1: T wins SLOC and McCabeSum, loses McCabeMax -> T wins F1. F3 tie. F4: C wins. F5: T wins Coverage.
t <- row(5, SLOC = 10, McCabeSum = 5, McCabeMax = 4, Duplication = 0.1, TypeEscapes = 3, Coverage = 0.9)
c <- row(5, SLOC = 12, McCabeSum = 6, McCabeMax = 3, Duplication = 0.1, TypeEscapes = 1, Coverage = 0.8)
check(stage_score(t, c) == 1, "score = F1 (T) + F5 (T) - F4 (C) = 1")
check(metric_win(NA, 1, -1) == 0, "a missing value is a tie")
t2 <- rbind(row(4, SLOC = 1), row(5, SLOC = 1)); c2 <- row(4, SLOC = 2)
check(pair_score(t2, c2) == 1, "the pair score uses the last stage both completed")
s <- sign_test(c(1, 2, 1, -1, 0, 3, 1, 1, 1, 2))
check(s$n == 9 && s$positive == 8 && abs(s$p - binom.test(8, 9)$p.value) < 1e-12, "sign test drops ties")

# Reading a trial record: design.tsv plus the F5 rates from testability.jsonl
# (the last line of a stage wins; a rate without a denominator is NA).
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
unlink(file.path(rec, "testability.jsonl"))
check(all(is.na(read_trial(rec)$Coverage)), "F5 is NA without testability.jsonl")

# Pair scores of the accepted pairs of a runs directory (done.txt).
runs <- tempfile(); d <- file.path(runs, "pair7", "attempt2")
for (g in c("T", "C")) dir.create(file.path(d, g), recursive = TRUE)
writeLines(c("stage\tSLOC", "4\t10"), file.path(d, "T", "design.tsv"))
writeLines(c("stage\tSLOC", "4\t12"), file.path(d, "C", "design.tsv"))
writeLines("7 a attempt2", file.path(runs, "done.txt"))
ps <- pair_scores(runs)
check(identical(ps$pair, "7") && ps$score == 1, "pair scores from done.txt")
if (length(failures) > 0) quit(status = 1)
cat("all checks passed\n")
