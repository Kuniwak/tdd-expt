# The projected computing time of the primary analysis after the pilot
# (formal-plan.md 2.3, assumptions-goal2.md G24, G37, G130, G133): fits
# simulated data of |P| pairs over the stages of the plan, with the given
# share of trials truncated, and multiplies the mean seconds per fit by the
# fits of run_primary.R: the primary table and the three sensitivity sets of
# 3.6 (DR-118, decision 4). Prints whether the projection exceeds 24 hours and
# the interval= to pass to run_primary.R.
#
# Usage: Rscript run_timing.R <|P|> stage_plan=<stage-plan.txt> [key=value ...]
#   B_perm=2000 B_boot=1000   the values fixed in 2.3
#   cens=0.2     the share of truncated trials (the most cmd/caps allows,
#                formal-plan.md 1.11)
#   reps=5       simulated data sets; each is fitted 3 times
#   seed=1
# It reads no data of the experiment.
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "timing.R"))

args <- commandArgs(trailingOnly = TRUE)
if (length(args) < 1) stop("usage: run_timing.R <|P|> stage_plan=<stage-plan.txt> [key=value ...]")
n_pairs <- as.integer(args[1])
opt <- list(B_perm = "2000", B_boot = "1000", cens = "0.2", reps = "5", seed = "1")
for (a in args[-1]) { kv <- strsplit(a, "=", fixed = TRUE)[[1]]; opt[[kv[1]]] <- paste(kv[-1], collapse = "=") }
if (is.null(opt$stage_plan)) stop("give stage_plan=<stage-plan.txt> (harness/cmd/paircount -write-stage-plan)")
plan <- plan_from_options(opt)
B_perm <- as.integer(opt$B_perm); B_boot <- as.integer(opt$B_boot); seed <- as.integer(opt$seed)

cap <- censoring_cap(as.numeric(opt$cens), plan, seed = seed)
spf <- seconds_per_fit(n_pairs, plan, cap, as.integer(opt$reps), seed)
relabel <- permutation_fits(n_pairs, B_perm)
boot_hours <- projected_hours(spf$mean, n_pairs, B_perm, B_boot, "boot")
model_hours <- projected_hours(spf$mean, n_pairs, B_perm, B_boot, "model")
all_boot <- analysis_hours(spf$mean, n_pairs, B_perm, B_boot, "boot")
all_model <- analysis_hours(spf$mean, n_pairs, B_perm, B_boot, "model")
cat(sprintf("pairs %d, stages %d..%d, truncated trials %.0f%% (cap %.2f)\n", n_pairs, first_stage, plan$n, 100 * as.numeric(opt$cens), cap))
cat(sprintf("seconds per fit: mean %.2f over %d fits\n", spf$mean, spf$fits))
cat(sprintf("fits per metric: %d (observed 1, relabelings %d (%s), bootstrap %d)\n",
            primary_fits(n_pairs, B_perm, B_boot, "boot"), relabel, if (2^n_pairs <= B_perm) "all" else "random", B_boot))
cat(sprintf("projected hours of the primary table for 2 metrics: %.1f with bootstrap intervals, %.1f with model intervals\n", boot_hours, model_hours))
cat(sprintf("projected hours of the primary analysis (primary table and 3 sensitivity sets): %.1f with bootstrap intervals, %.1f with model intervals\n", all_boot, all_model))
exceeds <- exceeds_limit(all_boot)
cat(sprintf("exceeds 24 hours: %s\n", if (exceeds) "yes" else "no"))
cat(sprintf("run_primary.R: interval=%s\n", if (exceeds) "model" else "boot"))
