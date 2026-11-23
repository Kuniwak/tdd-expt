# The projected computing time of the primary analysis (formal-plan.md 2.3):
# the seconds per fit on simulated data of the main experiment's size and
# stages, times the fits of the permutation test and the pair bootstrap of the
# primary table and of the sensitivity sets of 3.6 (DR-118, decision 4). When
# the projection exceeds 24 hours, the intervals of 4.1 and the effect
# standard errors of 2.6 come from the model's standard errors in place of
# the bootstrap (run_primary.R interval=model); the permutation test stays.

source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "inference.R"))

# The relabelings the permutation test fits (2.3): every one when
# 2^|P| <= B_perm, otherwise B_perm.
permutation_fits <- function(n_pairs, B_perm = 2000) if (2^n_pairs <= B_perm) 2^n_pairs else B_perm

# The fits of one metric in primary_metric: the observed fit, the
# relabelings, and B_boot bootstrap replicates unless the intervals come
# from the model.
primary_fits <- function(n_pairs, B_perm = 2000, B_boot = 1000, interval = c("boot", "model")) {
  interval <- match.arg(interval)
  1 + permutation_fits(n_pairs, B_perm) + if (interval == "boot") B_boot else 0
}

# The projected hours of the primary table (both metrics).
projected_hours <- function(seconds_per_fit, n_pairs, B_perm = 2000, B_boot = 1000, interval = "boot", metrics = 2) {
  metrics * primary_fits(n_pairs, B_perm, B_boot, interval) * seconds_per_fit / 3600
}

# The projected hours of the primary analysis: the primary table and the
# sensitivity sets of 3.6, which leave out the marked pairs. How many pairs
# are marked is known only after the main experiment, so each set is taken
# to leave out one pair, and its fits to take as long as those of |P| pairs
# (G133).
analysis_hours <- function(seconds_per_fit, n_pairs, B_perm = 2000, B_boot = 1000, interval = "boot", metrics = 2, sets = 3) {
  projected_hours(seconds_per_fit, n_pairs, B_perm, B_boot, interval, metrics) +
    sets * projected_hours(seconds_per_fit, n_pairs - 1, B_perm, B_boot, interval, metrics)
}

# The rule of 2.3: the computation is expected to exceed 24 hours.
exceeds_limit <- function(hours, limit = 24) hours > limit

# Simulated data of the stage plan, with the parameters of the estimate of
# G24 (check_inference.R) and trials truncated at cap.
timing_data <- function(n_pairs, plan, cap = Inf, seed = 1) {
  beta <- c(intercept = 0, l = 0.8, group = -0.1, group_l = -0.05, type_b = 0.1, type_c = 0.2, milestone = 0.5)
  simulate_data(n_pairs, beta, sv = 0.3, su0 = 0.4, su1 = 0.2, rho = 0.3, se = 0.5, phi = 0.4, cap = cap,
                stages = plan$stages, center = plan$center, milestones = plan$milestones, seed = seed)
}

# The cap that truncates the share target of the simulated trials. A trial
# is truncated exactly when its largest value reaches the cap, so the cap is
# a quantile of the trials' largest values on data simulated without one.
censoring_cap <- function(target, plan, n_pairs = 200, seed = 1) {
  if (target <= 0) return(Inf)
  d <- timing_data(n_pairs, plan, Inf, seed)
  unname(quantile(tapply(d$y, d$trial, max), 1 - target, type = 1))
}

# The mean seconds per fit over reps simulated data sets, each fitted as
# observed, relabeled and resampled (the three kinds of fits of 2.3 and 4.1).
seconds_per_fit <- function(n_pairs, plan, cap, reps = 5, seed = 1) {
  times <- unlist(lapply(seq_len(reps), function(r) {
    d <- timing_data(n_pairs, plan, cap, seed + r)
    set.seed(seed + r)
    vapply(list(d, permute_groups(d), resample_pairs(d)), function(x) system.time(estimate(x))[["elapsed"]], numeric(1))
  }))
  list(mean = mean(times), fits = length(times))
}
