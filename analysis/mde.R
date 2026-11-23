# MDE of the primary hypotheses (formal-plan.md 3.5): the smallest |gamma| and
# |delta| detected with power 0.8 at Holm's first level 0.0125, by simulating
# the experiment of |P| pairs over stages 4..n from variance components.
#
# The test in the simulation is the Wald test with the model's standard error,
# an approximation of the studentized permutation test of 2.3, which would
# cost B_perm fits per simulated data set (assumptions-goal2.md G23).
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "model.R"))

# Variance components from pooled data without group terms (G23): pilot
# stages 4..5 and calibration stages 4..43, both groups together.
variance_components <- function(d) {
  d$group <- 0
  f <- fit_simplified(d)
  if (is.null(f)) stop("the pooled model did not converge")
  p <- f$par
  get <- function(name, transform, default) if (name %in% names(p)) transform(p[[name]]) else default
  list(sv = get("log_sv", exp, 0), su0 = get("log_su0", exp, 0), su1 = get("log_su1", exp, 0),
       rho = get("z_rho", tanh, 0), se = get("log_se", exp, 0), phi = get("z_phi", tanh, 0),
       flags = f$flags, beta = f$beta)
}

# Power for an effect on gamma or delta.
# plan is the stage plan (stages.R): the simulated stages, the centre of
# l_k and the milestones (G75).
power_at <- function(vc, n_pairs, effect, which = c("group", "group_l"), reps = 200, alpha = 0.0125, plan = stage_plan(), seed = 1) {
  which <- match.arg(which)
  beta <- c(intercept = 0, l = vc$beta[["l"]], group = 0, group_l = 0, type_b = 0, type_c = 0, milestone = if ("milestone" %in% names(vc$beta)) vc$beta[["milestone"]] else 0)
  beta[[which]] <- effect
  hits <- 0
  for (r in seq_len(reps)) {
    d <- simulate_data(n_pairs, beta, vc$sv, vc$su0, vc$su1, vc$rho, vc$se, vc$phi, stages = plan$stages,
                       center = plan$center, milestones = plan$milestones, seed = seed + r)
    f <- fit_simplified(d)
    if (!is.null(f) && is.finite(f$se[[which]]) && abs(f$beta[[which]] / f$se[[which]]) >= qnorm(1 - alpha / 2)) hits <- hits + 1
  }
  hits / reps
}

# The MDE by bisection on the effect size, for which in {"group", "group_l"}.
mde <- function(vc, n_pairs, which, lo = 0, hi = 2, tol = 0.01, ...) {
  while (hi - lo > tol) {
    mid <- (lo + hi) / 2
    if (power_at(vc, n_pairs, mid, which, ...) >= 0.8) hi <- mid else lo <- mid
  }
  hi
}
