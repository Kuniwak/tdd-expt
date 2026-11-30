# Checks of inference.R: Holm's procedure, the permutation and bootstrap
# machinery on simulated data, and the computing time per fit, from which
# B_boot and B_perm are chosen after the pilot (formal-plan.md 2.3).
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "inference.R"))

failures <- character()
check <- function(ok, what) {
  cat(if (ok) "PASS" else "FAIL", what, "\n")
  if (!ok) failures <<- c(failures, what)
}

# Holm (2.4).
p <- c(tok_g = 0.01, tok_d = 0.04, time_g = 0.013, time_d = 0.5)
check(identical(unname(holm(p)), c(TRUE, FALSE, TRUE, FALSE)), "Holm rejects 0.01 (<= 0.0125) and 0.013 (<= 0.0167), stops at 0.04 (> 0.025)")
check(!any(holm(c(a = 0.02, b = 0.02, c = 0.02, d = 0.02))), "Holm rejects nothing when the smallest p exceeds alpha/4")

sim <- function(gamma, delta, n_pairs, seed, cap = Inf) {
  beta <- c(intercept = 0, l = 0.8, group = gamma, group_l = delta, type_b = 0.1, type_c = 0.2, milestone = 0.5)
  simulate_data(n_pairs, beta, sv = 0.3, su0 = 0.4, su1 = 0.2, rho = 0.3, se = 0.5, phi = 0.4, cap = cap, seed = seed)
}

# A pair bootstrap may draw only pairs whose T trial has no rows (a model on
# late stages): the group columns are then zero and dropped from the design,
# and the replicate is not estimable rather than an error (G159).
d0 <- sim(0, 0, 4, 5)
d0 <- d0[d0$group == 0, ]
e0 <- tryCatch(estimate(d0), error = function(e) conditionMessage(e))
check(is.numeric(e0) && all(is.na(e0[c("group", "group_l", "se_group", "se_group_l", "cov_group")])),
      "estimate gives NA, not an error, on data without a T row")

# Permutation keeps the pair structure and the request type.
d <- sim(0, 0, 8, 1)
set.seed(2)
q <- permute_groups(d)
check(all(tapply(q$group, q$pair, function(g) setequal(unique(g), c(0, 1)))), "every pair keeps one trial per group after permutation")
check(identical(q$type, d$type) && identical(q$y, d$y), "permutation changes only the group labels")

# A large effect is detected; p values lie in [1/(B+1), 1].
B <- 39
big <- permutation_test(sim(-1.0, -0.5, 10, 3), B, se = "model")
null <- permutation_test(sim(0, 0, 10, 4), B, se = "model")
cat(sprintf("  large effect p: %.3f %.3f; no effect p: %.3f %.3f; seconds %.0f + %.0f\n", big$p[1], big$p[2], null$p[1], null$p[2], big$seconds, null$seconds))
check(all(big$p < null$p) && big$p[1] <= 0.05, "a large effect gives smaller p values than no effect")
check(all(null$p >= 1 / (B + 1) & null$p <= 1), "p values lie in [1/(B+1), 1]")

# With few pairs every relabeling is enumerated once: 4 pairs, 16 relabelings.
small <- permutation_test(sim(-1.0, -0.5, 4, 7), 100, se = "model")
check(isTRUE(small$exact) && all(small$p >= 1 / 16) && all(abs(small$p * 16 - round(small$p * 16)) < 1e-9),
      "with 2^|P| <= B_perm the test enumerates every relabeling (p in multiples of 1/16)")

# Bootstrap standard errors are close to the model's on uncensored data.
set.seed(5)
dd <- sim(-0.2, -0.1, 20, 5)
s_boot <- statistics(dd, "boot", B_boot = 60)
s_model <- statistics(dd, "model")
cat(sprintf("  se gamma: boot %.3f model %.3f; se delta: boot %.3f model %.3f\n", s_boot$se[1], s_model$se[1], s_boot$se[2], s_model$se[2]))
check(all(abs(log(s_boot$se / s_model$se)) < log(1.6)), "bootstrap and model standard errors agree within a factor of 1.6")
ci <- percentile_interval(s_boot$boot)
check(all(ci[1, ] < s_boot$est[c("group", "group_l")] & s_boot$est[c("group", "group_l")] < ci[2, ]), "the percentile interval contains the estimate")

# Computing time per fit on main-experiment-sized data (|P| = 20, stages
# 4..43, 18% censored), to plan B_boot and B_perm after the pilot.
times <- vapply(1:5, function(i) system.time(estimate(sim(-0.1, -0.05, 20, 100 + i, cap = 2.2)))[["elapsed"]], numeric(1))
per_fit <- median(times)
cat(sprintf("  seconds per fit (20 pairs, stages 4-43): median %.2f\n", per_fit))
for (cfg in list(c(1000, 200), c(1000, 100), c(2000, 0))) {
  fits <- if (cfg[2] > 0) (cfg[1] + 1) * (cfg[2] + 1) else cfg[1] + 1
  cat(sprintf("  B_perm %d, B_boot %d: %d fits per metric, about %.1f hours for 2 metrics\n", cfg[1], cfg[2], fits, 2 * fits * per_fit / 3600))
}

if (length(failures) > 0) {
  cat(length(failures), "checks failed\n")
  quit(status = 1)
}
cat("all checks passed\n")
