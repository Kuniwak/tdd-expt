# Checks of exclude.R on a synthetic runs directory.
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "exclude.R"))
failures <- character()
check <- function(ok, what) { ok <- isTRUE(ok); cat(if (ok) "PASS" else "FAIL", what, "\n"); if (!ok) failures <<- c(failures, what) }

runs <- tempfile(); dir.create(runs)
writeLines(c("1 a attempt1", "2 b attempt2", "3 c attempt1", "4 a attempt1"), file.path(runs, "done.txt"))
summary <- function(pair, attempt, g, ts) {
  d <- file.path(runs, paste0("pair", pair), attempt, g); dir.create(d, recursive = TRUE)
  writeLines(sprintf('{"snapshots": 3, "imports_typescript": %s}', if (ts) "true" else "false"), file.path(d, "replay-summary.json"))
}
summary(1, "attempt1", "T", FALSE); summary(1, "attempt1", "C", FALSE)
summary(2, "attempt2", "T", FALSE); summary(2, "attempt2", "C", TRUE)   # one trial loads typescript
summary(3, "attempt1", "T", FALSE)                                    # C has no summary
host <- file.path(runs, "hostmon.tsv")
writeLines(c("pair\tattempt\tstart\tend\tlogged\tsamples\tpressure_max\tpressure2_s\tvm_mem_max_pct\tswap_max_mb\tswapin_max_rate\toom\tdie\tvm_pid_changed\troot_free_min_kb\tgap_s\texceeded",
             "1\t1\ts\te\tyes\t10\t1\t0\t50\t0\t0\t0\t0\tno\t1\t0\t-",
             "2\t1\ts\te\tyes\t10\t2\t9\t95\t0\t0\t0\t0\tno\t1\t0\tvm-mem,pressure",   # a retried attempt, not the accepted one
             "2\t2\ts\te\tyes\t10\t1\t0\t50\t0\t0\t0\t0\tno\t1\t0\t-",
             "3\t1\ts\te\tyes\t10\t2\t9\t95\t0\t0\t1\t0\tno\t1\t0\tvm-mem,oom"), host)

m <- exclusion_marks(runs, host)
check(identical(m$pair, c("1", "2", "3", "4")), "a row per accepted pair, in done.txt order")
check(identical(m$host, c(FALSE, FALSE, TRUE, NA)), "the host mark of the accepted attempt only; NA without a report row")
check(identical(m$host_conditions[3], "vm-mem,oom"), "the conditions met are kept")
check(identical(m$typescript, c(FALSE, TRUE, FALSE, NA)), "typescript: either trial; NA without any summary")
check(identical(excluded_pairs(m, "host"), "3") && identical(excluded_pairs(m, "typescript"), "2") && identical(excluded_pairs(m, "both"), c("2", "3")),
      "the pairs each sensitivity analysis leaves out; unknown marks are kept")
d <- data.frame(pair = c("1", "2", "3", "3"), y = 1:4)
check(identical(drop_pairs(d, c("3"))$y, 1:2), "drop_pairs removes every row of the pairs")
k <- mark_counts(m)
check(k[["host"]] == 1 && k[["host_unknown"]] == 1 && k[["typescript"]] == 1 && k[["vm-mem"]] == 1 && k[["oom"]] == 1 && k[["pressure"]] == 0,
      "the counts to report")
check(all(is.na(exclusion_marks(runs)$host)), "without the monitor's report every host mark is NA")

if (length(failures) > 0) quit(status = 1)
cat("all checks passed\n")
