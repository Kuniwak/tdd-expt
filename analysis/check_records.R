# Checks of records.R and of the readers of the runs directory on both
# layouts of an attempt directory (DR-109, decision 2): records T and C, or
# records with random names mapped to the groups by groups.tsv.
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "prior.R"))
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "exclude.R"))
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "compliance.R"))
failures <- character()
check <- function(ok, what) { ok <- isTRUE(ok); cat(if (ok) "PASS" else "FAIL", what, "\n"); if (!ok) failures <<- c(failures, what) }

runs <- tempfile(); dir.create(runs)
writeLines(c("1 a attempt1", "2 b attempt2"), file.path(runs, "done.txt"))
old <- file.path(runs, "pair1", "attempt1"); new <- file.path(runs, "pair2", "attempt2")
dir.create(new, recursive = TRUE)
writeLines(c("0a1b2c3d4e5f\tC", "f0e1d2c3b4a5\tT"), file.path(new, "groups.tsv"))
# Each record's SLOC at stage 4: 10 for the T trial, 20 for the C trial.
for (r in list(list(file.path(old, "T"), 10), list(file.path(old, "C"), 20),
               list(file.path(new, "f0e1d2c3b4a5"), 10), list(file.path(new, "0a1b2c3d4e5f"), 20))) {
  dir.create(r[[1]], recursive = TRUE)
  writeLines(c("stage\tSLOC", sprintf("4\t%d", r[[2]])), file.path(r[[1]], "design.tsv"))
  writeLines(c("stage\tq\tq_new\tq_old\tq_invalid", sprintf("4\t%g\t0\t0\t0", r[[2]] / 100)), file.path(r[[1]], "stage-end.tsv"))
}
writeLines('{"imports_typescript": true}', file.path(new, "0a1b2c3d4e5f", "replay-summary.json"))

tr <- attempt_trials(old)
check(identical(sapply(tr, `[[`, "group"), c("T", "C")) && identical(tr[[1]]$dir, file.path(old, "T")), "the old layout: T and C")
tr <- attempt_trials(new)
check(identical(sapply(tr, `[[`, "group"), c("T", "C")) && identical(tr[[1]]$dir, file.path(new, "f0e1d2c3b4a5")) &&
      identical(tr[[2]]$dir, file.path(new, "0a1b2c3d4e5f")), "the new layout: the names of groups.tsv, T first")
bad <- tempfile(); dir.create(bad); writeLines(c("0a1b2c3d4e5f\tT", "f0e1d2c3b4a5\tT"), file.path(bad, "groups.tsv"))
check(inherits(try(attempt_trials(bad), silent = TRUE), "try-error"), "a groups file without one trial of each group fails")

check(identical(record_group(file.path(old, "C")), "C") && identical(record_group(paste0(file.path(new, "f0e1d2c3b4a5"), "/")), "T") &&
      identical(record_group(file.path(new, "0a1b2c3d4e5f")), "C"), "the group of a record path in either layout")
check(is.na(record_group(file.path(new, "000000000000"))) && is.na(record_group(file.path(runs, "elsewhere"))), "NA for a record the layout does not know")

d <- read_design(runs)
check(identical(d$trial, c("1-T", "1-C", "2-T", "2-C")) && identical(d$group, c(1L, 0L, 1L, 0L)) && identical(d$SLOC, c(10L, 20L, 10L, 20L)),
      "read_design reads the groups of both layouts")
p <- read_prior(runs)
check(identical(p$trial, c("1-T", "1-C", "2-T", "2-C")) && isTRUE(all.equal(p$q, c(0.1, 0.2, 0.1, 0.2))), "read_prior reads the groups of both layouts")
m <- exclusion_marks(runs)
check(identical(m$typescript, c(NA, TRUE)), "exclusion_marks reads the records of both layouts")

c <- read_compliance(runs)
check(identical(c$trials$trial, c("1-T", "1-C", "2-T", "2-C")) && identical(c$trials$group, c(1L, 0L, 1L, 0L)) && c$failed == 4,
      "read_compliance reads the groups of both layouts")

coding <- tempfile(); dir.create(coding)
writeLines(c("id\trecord\tstage", paste0("s1\t", file.path(new, "f0e1d2c3b4a5"), "\t4"), paste0("s2\t", file.path(old, "C"), "\t4")), file.path(coding, "key.tsv"))
writeLines(c("id\tcategory", "s1\taaa", "s2\tbbb"), file.path(coding, "codes.tsv"))
k <- read_codes(coding)
check(identical(k$group[order(k$id)], c("T", "C")) && identical(k$pair[order(k$id)], c("2", "1")), "read_codes takes the group of either layout")

if (length(failures) > 0) quit(status = 1)
cat("all checks passed\n")
