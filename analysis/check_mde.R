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
if (!ok) { cat("FAIL\n"); quit(status = 1) }
cat("all checks passed\n")
