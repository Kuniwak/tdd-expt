# Smoke check of mde.R on known components: power grows with the effect, and
# the MDE lies between effects of low and high power.
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "mde.R"))
vc <- list(sv = 0.3, su0 = 0.4, su1 = 0.2, rho = 0.3, se = 0.5, phi = 0.4, beta = c(l = 0.8, milestone = 0.5))
t0 <- proc.time()[["elapsed"]]
p_small <- power_at(vc, 10, 0.05, "group", reps = 20)
p_large <- power_at(vc, 10, 1.5, "group", reps = 20)
cat(sprintf("  power at gamma 0.05: %.2f, at 1.5: %.2f (%.0f s)\n", p_small, p_large, proc.time()[["elapsed"]] - t0))
m <- mde(vc, 10, "group", lo = 0, hi = 2, tol = 0.2, reps = 20)
cat(sprintf("  MDE of gamma with 10 pairs (coarse): %.2f\n", m))
ok <- p_small < p_large && p_large >= 0.8 && m > 0.05 && m < 2
d <- simulate_data(6, c(intercept = 0, l = 0.8, group = 0, group_l = 0, type_b = 0, type_c = 0, milestone = 0.5), 0.3, 0.4, 0.2, 0.3, 0.5, 0.4, seed = 3)
est <- variance_components(d)
cat(sprintf("  variance components from 6 simulated pairs: se %.2f (true 0.5), phi %.2f (true 0.4)\n", est$se, est$phi))
ok <- ok && abs(est$se - 0.5) < 0.15
# The pilot's stage 5 is a temporary milestone (formal-plan.md 1.2, 3.3):
# pooled data may set the milestone column itself (G23, G37).
d5 <- data.frame(pair = "1", trial = "1-T", group = 0, type = "a", stage = c(4, 5), y = 0, cens = 0, milestone = c(0, 1))
m5 <- identical(unname(design(d5)$X[, "milestone"]), c(0, 1))
m6 <- identical(unname(design(d5[, names(d5) != "milestone"])$X[, "milestone"]), c(0, 0))
cat(sprintf("  milestone column: given %s, derived %s\n", m5, m6))
ok <- ok && m5 && m6
# After a cut of 3.4 the simulation runs over stages 4..n with the cut's
# centre and milestones (G75).
p29 <- stage_plan(29)
d29 <- simulate_data(2, c(intercept = 0, l = 0.8, group = 0, group_l = 0, type_b = 0, type_c = 0, milestone = 0.5), 0.3, 0.4, 0.2, 0.3, 0.5, 0.4,
                     stages = p29$stages, center = p29$center, milestones = p29$milestones, seed = 4)
c29 <- max(d29$stage) == 29 && all(d29$center == p29$center) && identical(d29$milestone == 1, d29$stage %in% c(19, 28, 29)) &&
  isTRUE(all.equal(unname(design(d29)$X[, "l"]), log(d29$stage) - mean(log(4:29))))
pw29 <- power_at(vc, 10, 1.5, "group", reps = 5, plan = p29)
cat(sprintf("  cut to n = 29: simulated stages, centre and milestones %s; power at gamma 1.5 %.2f\n", c29, pw29))
ok <- ok && c29 && pw29 >= 0 && pw29 <= 1
if (!ok) { cat("FAIL\n"); quit(status = 1) }
cat("all checks passed\n")
