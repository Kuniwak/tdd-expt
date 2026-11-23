# Checks of timing.R and run_timing.R: the count of fits of the primary
# analysis, the projected hours, the cap that censors a given share of the
# simulated trials, and the script on a tiny setting (formal-plan.md 2.3).
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "timing.R"))
failures <- character()
check <- function(ok, what) { ok <- isTRUE(ok); cat(if (ok) "PASS" else "FAIL", what, "\n"); if (!ok) failures <<- c(failures, what) }

# Relabelings: every one when 2^|P| <= B_perm, otherwise B_perm.
check(permutation_fits(3, 2000) == 8 && permutation_fits(10, 2000) == 1024 && permutation_fits(11, 2000) == 2000 && permutation_fits(20, 2000) == 2000,
      "relabelings: 2^|P| up to B_perm, then B_perm")
check(primary_fits(20, 2000, 1000, "boot") == 3001 && primary_fits(20, 2000, 1000, "model") == 2001 && primary_fits(8, 2000, 1000, "boot") == 1257,
      "fits per metric: the observed fit, the relabelings, and the bootstrap replicates unless the intervals come from the model")
check(abs(projected_hours(1.2, 20) - 2 * 3001 * 1.2 / 3600) < 1e-12 && abs(projected_hours(1.2, 20, interval = "model") - 2 * 2001 * 1.2 / 3600) < 1e-12,
      "projected hours for 2 metrics")
check(exceeds_limit(24.01) && !exceeds_limit(24) && !exceeds_limit(2), "the limit is more than 24 hours")

# The primary analysis: the primary table and the three sensitivity sets of
# 3.6, each on at most |P| - 1 pairs (DR-118, decision 4; G133).
check(abs(analysis_hours(1.2, 20) - (projected_hours(1.2, 20) + 3 * projected_hours(1.2, 19))) < 1e-12 &&
        abs(analysis_hours(1.2, 20, interval = "model") - (projected_hours(1.2, 20, interval = "model") + 3 * projected_hours(1.2, 19, interval = "model"))) < 1e-12,
      "the primary analysis: the primary table and three sensitivity sets of |P| - 1 pairs")
check(abs(analysis_hours(1, 10) - 2 * (1 + 1024 + 1000 + 3 * (1 + 512 + 1000)) / 3600) < 1e-12,
      "the sensitivity sets relabel |P| - 1 pairs")

# The cap censors the target share of the simulated trials.
p34 <- stage_plan(34)
cap <- censoring_cap(0.2, p34)
d <- timing_data(200, p34, cap, seed = 99)
share <- mean(tapply(d$cens, d$trial, max))
cat(sprintf("  cap %.2f censors %.1f%% of 400 fresh trials\n", cap, 100 * share))
check(abs(share - 0.2) < 0.05, "the cap censors about 20% of fresh trials")
check(censoring_cap(0.4, p34) < cap && censoring_cap(0, p34) == Inf, "a larger share needs a lower cap; no censoring needs none")
check(identical(sort(unique(d$stage)), p34$stages) && identical(unique(d$center), p34$center), "the timing data follow the stage plan")

# run_timing.R on a tiny setting: a plan file of the 29-stage cut, 4 pairs.
dir <- tempfile(); dir.create(dir)
plan_file <- file.path(dir, "stage-plan.txt")
writeLines(c("# plan of 3.4", paste(c(1:28, 42), collapse = " ")), plan_file)
out <- system2("Rscript", c(file.path(model_dir, "run_timing.R"), "4", paste0("stage_plan=", plan_file), "reps=1", "B_perm=2000", "B_boot=1000"),
               stdout = TRUE, stderr = FALSE)
cat(paste0("  | ", out), sep = "\n")
status <- attr(out, "status")
check(is.null(status) || status == 0, "run_timing.R runs")
check(any(grepl("stages 4..29", out, fixed = TRUE)) && any(grepl("relabelings 16 (all)", out, fixed = TRUE)) && any(grepl("bootstrap 1000", out, fixed = TRUE)),
      "run_timing.R reports the stages, the relabelings and the bootstrap replicates")
check(any(grepl("^exceeds 24 hours: no$", out)) && any(grepl("^run_primary.R: interval=boot$", out)), "run_timing.R decides the intervals of a small computation")
check(any(grepl("^projected hours of the primary analysis \\(primary table and 3 sensitivity sets\\):", out)) && !any(grepl("reference", out, fixed = TRUE)),
      "run_timing.R decides on the primary analysis with the sensitivity sets")
bad <- suppressWarnings(system2("Rscript", c(file.path(model_dir, "run_timing.R"), "4"), stdout = FALSE, stderr = FALSE))
check(bad != 0, "run_timing.R needs the stage plan")

if (length(failures) > 0) quit(status = 1)
cat("all checks passed\n")
