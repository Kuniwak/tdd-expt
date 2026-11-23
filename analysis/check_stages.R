# Checks of the plans of stages in stages.R: the plan files of the harness
# (stage.Plan), the positions of a record's stages, and the stage plan they
# give the analysis (formal-plan.md 3.4, G75).
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "stages.R"))
failures <- character()
check <- function(ok, what) { ok <- isTRUE(ok); cat(if (ok) "PASS" else "FAIL", what, "\n"); if (!ok) failures <<- c(failures, what) }
fails <- function(expr) inherits(tryCatch(expr, error = function(e) e), "error")

dir <- tempfile(); dir.create(dir)
write_plan <- function(name, text) { path <- file.path(dir, name); writeLines(text, path); path }
# The files as harness/stage writes them (Plan.Format).
full <- write_plan("full.txt", c("# cut: none (formal-plan.md 3.4)", paste(1:43, collapse = " ")))
ts <- write_plan("ts.txt", c("# cut: typescript (formal-plan.md 3.4)", paste(c(1:32, 42, 43), collapse = " ")))
jd <- write_plan("jd.txt", c("# cut: typescript+jsduck (formal-plan.md 3.4)", paste(c(1:28, 42), collapse = " ")))

for (path in c(full, ts, jd)) {
  p <- stage_plan_from_file(path)
  q <- stage_plan(p$n)
  check(identical(p$milestones, as.integer(q$milestones)) || isTRUE(all.equal(p$milestones, q$milestones)),
        paste("the milestones of", basename(path), "are those of the table of 3.4"))
  check(isTRUE(all.equal(p$center, q$center)) && identical(p$stages, q$stages), paste("the centre and stages of", basename(path)))
}
check(stage_plan_from_file(ts)$n == 34 && stage_plan_from_file(jd)$n == 29, "n is the number of stages of the plan")
check(stage_plan_from_file(ts, center = 2.5)$center == 2.5, "the centre can be given with a plan")
check(fails(read_stage_order(write_plan("bad.txt", "1 2 3"))), "a plan that is not a cut of 3.4 is refused")
check(fails(read_stage_order(write_plan("bad2.txt", paste(c(1:28, 42, 43), collapse = " ")))), "the deletion without JSDuck is refused")
check(identical(read_stage_order(write_plan("comments.txt", c("# a", "1 2 3 4 5 6 7 8 9 10 # b", paste(11:32, collapse = "\t"), "42", "43"))), as.integer(c(1:32, 42, 43))),
      "comments and any white space are read")

# A record's stages: positions in its plan.
rec <- file.path(dir, "rec"); dir.create(rec)
check(identical(record_stage_order(rec), 1:43), "a record without a plan ran every stage")
invisible(file.copy(ts, file.path(rec, "stage-plan.txt")))
o <- record_stage_order(rec)
check(identical(renumber_stages(c(1, 32, 42, 43, NA), o), c(1L, 32L, 33L, 34L, NA)), "the mode and deletion stages are the 33rd and 34th after the TypeScript cut")
check(fails(renumber_stages(c(1, 35), o)), "a stage outside the plan stops the reading")
check(identical(renumber_stages(c(5, 42, 43), 1:43), c(5L, 42L, 43L)), "every stage keeps its number")

# The options of the run_*.R scripts.
check(plan_from_options(list(stage_plan = jd))$n == 29 && identical(plan_from_options(list(stage_plan = jd))$milestones, c(19L, 28L, 29L)), "stage_plan= gives n and the milestones")
check(fails(plan_from_options(list(stage_plan = jd, n = "29"))), "stage_plan= with n= is refused")
check(plan_from_options(list(n = "34"))$n == 34, "n= still works without a plan")

# The readers of the trial records number the stages as the record's plan
# runs them.
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "prior.R"))
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "compliance.R"))
write.table(data.frame(stage = c(32, 42, 43), loc = c(1, 2, 3)), file.path(rec, "design.tsv"), sep = "\t", quote = FALSE, row.names = FALSE)
check(identical(read_trial(rec)$stage, c(32L, 33L, 34L)), "read_trial numbers the stages of a cut plan's record")
write.table(data.frame(stage = c(42, 43), q = 0.1, q_new = 0.1, q_old = 0, q_invalid = 0), file.path(rec, "stage-end.tsv"), sep = "\t", quote = FALSE, row.names = FALSE)
check(identical(read_prior_trial(rec)$stage, c(33L, 34L)), "read_prior_trial numbers the stages of a cut plan's record")
writeLines('{"by_stage":[{"stage":42,"test_first":1,"deemed":0,"test_last":0,"no_test":0,"rho_plus":1,"rho_minus":0}],"refactoring":{"by_stage":[{"stage":43,"share":0.5}]}}',
           file.path(rec, "compliance-secondary.json"))
j <- read_secondary(rec)
check(identical(as.integer(j$by_stage$stage), 33L) && identical(as.integer(j$refactoring$by_stage$stage), 34L), "read_secondary numbers the stages of a cut plan's record")
full_rec <- file.path(dir, "full"); dir.create(full_rec)
write.table(data.frame(stage = c(41, 42, 43), loc = 1), file.path(full_rec, "design.tsv"), sep = "\t", quote = FALSE, row.names = FALSE)
check(identical(read_trial(full_rec)$stage, c(41L, 42L, 43L)), "a record without a plan keeps its stages' numbers")

if (length(failures) > 0) stop(length(failures), " check(s) failed")
cat("all checks passed\n")
