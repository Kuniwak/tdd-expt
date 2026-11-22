# Validates the TMB likelihood of model.cpp (DR-088):
#   1. without censoring, the full model matches nlme's ML fit exactly
#      (nested random effects, correlated random intercept and slope, AR(1));
#   2. with censoring, the random-intercept model matches GLMMadaptive's
#      censored normal fit (adaptive quadrature, so up to quadrature error);
#   3. with censoring, the full model recovers the parameters of simulated data.
# Exits non-zero when a check fails.

source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "model.R"))
suppressPackageStartupMessages({ library(nlme); library(GLMMadaptive) })

truth <- list(beta = c(intercept = 0, l = 0.8, group = -0.1, group_l = -0.05, type_b = 0.1, type_c = 0.2, milestone = 0.5),
              sv = 0.3, su0 = 0.4, su1 = 0.2, rho = 0.3, se = 0.5, phi = 0.4)
failures <- character()
check <- function(ok, what) {
  cat(if (ok) "PASS" else "FAIL", what, "\n")
  if (!ok) failures <<- c(failures, what)
}
sim <- function(n_pairs, cap, seed) {
  with(truth, simulate_data(n_pairs, beta, sv, su0, su1, rho, se, phi, cap = cap, seed = seed))
}
add_design <- function(d) {
  dm <- design(d)
  d$l <- dm$l; d$group_l <- d$group * d$l
  d$type_b <- as.numeric(d$type == "b"); d$type_c <- as.numeric(d$type == "c")
  d$milestone <- as.numeric(d$stage %in% milestones)
  d
}

# 1. Against nlme, without censoring.
d <- add_design(sim(20, Inf, 11))
f <- fit_model(d)
m <- lme(y ~ l + group + group_l + type_b + type_c + milestone, data = d,
         random = list(pair = ~1, trial = ~1 + l),
         correlation = corAR1(form = ~ stage | pair/trial), method = "ML",
         control = lmeControl(maxIter = 200, msMaxIter = 200, opt = "optim"))
cat(sprintf("  loglik: TMB %.6f, nlme %.6f\n", f$loglik, as.numeric(logLik(m))))
check(f$converged, "1. TMB full model converges without censoring")
check(abs(f$loglik - as.numeric(logLik(m))) < 1e-3, "1. log-likelihood equals nlme's")
check(max(abs(f$beta - fixef(m)[c("(Intercept)", "l", "group", "group_l", "type_b", "type_c", "milestone")])) < 1e-3,
      "1. fixed effects equal nlme's")

# 2. Against GLMMadaptive, with censoring, random intercept only.
d <- add_design(sim(20, 2.2, 12))
cat(sprintf("  censored trials: %d of %d\n", sum(d$cens), length(unique(d$trial))))
flags <- c(use_ar = 0, use_slope = 0, use_pair = 0, use_int = 1)
f <- fit_model(d, flags)
d$ind <- ifelse(d$cens == 1, 2L, 0L)
g <- mixed_model(fixed = cbind(y, ind) ~ l + group + group_l + type_b + type_c + milestone, random = ~ 1 | trial,
                 data = d, family = censored.normal(), nAGQ = 31)
cat(sprintf("  loglik: TMB %.6f, GLMMadaptive %.6f\n", f$loglik, as.numeric(logLik(g))))
check(sum(d$cens) > 0, "2. the data contain censored trials")
check(f$converged, "2. TMB random-intercept model converges with censoring")
check(abs(f$loglik - as.numeric(logLik(g))) < 0.01, "2. log-likelihood equals GLMMadaptive's (quadrature error < 0.01)")
check(max(abs(f$beta - fixef(g))) < 5e-3, "2. fixed effects equal GLMMadaptive's")

# 3. Recovery of the full model with censoring.
reps <- 40
est <- matrix(NA, reps, 2, dimnames = list(NULL, c("group", "group_l")))
times <- numeric(reps); conv <- logical(reps); censored <- numeric(reps)
for (i in seq_len(reps)) {
  d <- sim(20, 2.2, 100 + i)
  censored[i] <- mean(tapply(d$cens, d$trial, max))
  times[i] <- system.time(f <- fit_model(d))[["elapsed"]]
  conv[i] <- isTRUE(f$converged)
  if (conv[i]) est[i, ] <- f$beta[c("group", "group_l")]
}
bias <- colMeans(est, na.rm = TRUE) - truth$beta[c("group", "group_l")]
sdv <- apply(est, 2, sd, na.rm = TRUE)
cat(sprintf("  converged %d of %d; censored trials %.0f%%; seconds per fit: median %.2f, max %.2f\n",
            sum(conv), reps, 100 * mean(censored), median(times), max(times)))
cat(sprintf("  bias of gamma %.4f (sd %.4f), of delta %.4f (sd %.4f)\n", bias[1], sdv[1], bias[2], sdv[2]))
check(mean(conv) >= 0.9, "3. the full model converges in at least 90% of censored data sets")
check(all(abs(bias) < 2 * sdv / sqrt(sum(conv))), "3. gamma and delta are unbiased within two standard errors")

# 4. Two censored observations in one pair with correlated values: the
#    bivariate upper orthant probability against numerical integration.
d4 <- data.frame(pair = 1, trial = c("1-1", "1-0"), group = c(1, 0), type = "a", stage = 10,
                 y = c(0.3, -0.2), cens = c(1L, 1L))
p4 <- prepare(d4)
beta4 <- c(0.1, 0.5, -0.2, 0.05)[seq_len(ncol(p4$X))] # intercept, l, group, group_l: the all-zero columns are dropped
sv4 <- 0.6; su4 <- 0.4; se4 <- 0.5
data4 <- list(y = p4$d$y, cens = p4$d$cens, X = p4$X, l = p4$l, stage = as.integer(p4$d$stage), trial = p4$trial,
              pair_start = p4$pair_start, pair_len = p4$pair_len, gl_x = gl$x, gl_w = gl$w,
              use_ar = 0L, use_slope = 0L, use_pair = 1L, use_int = 1L)
pars4 <- list(beta = beta4, log_sv = log(sv4), log_su0 = log(su4), log_su1 = 0, z_rho = 0, log_se = log(se4), z_phi = 0)
obj4 <- MakeADFun(data4, pars4, map = list(log_su1 = factor(NA), z_rho = factor(NA), z_phi = factor(NA)), DLL = "model", silent = TRUE)
mu4 <- drop(p4$X %*% beta4)
v4 <- sv4^2 + su4^2 + se4^2
r4 <- sv4^2 / v4
a4 <- (p4$d$y - mu4) / sqrt(v4)
inner <- function(x) dnorm(x) * pnorm((r4 * x - a4[2]) / sqrt(1 - r4^2))
direct <- integrate(inner, a4[1], Inf, rel.tol = 1e-12)$value
cat(sprintf("  P(both censored): TMB %.10f, integrate %.10f (rho %.3f)\n", exp(-obj4$fn(obj4$par)), direct, r4))
check(abs(exp(-obj4$fn(obj4$par)) - direct) < 1e-10, "4. two correlated censored observations: probability equals numerical integration")

if (length(failures) > 0) {
  cat(length(failures), "checks failed\n")
  quit(status = 1)
}
cat("all checks passed\n")
