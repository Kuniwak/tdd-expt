# The exploratory hypothesis H_model of formal-plan.md 2.7 (DR-101): the
# weaker the subject model, the larger the group difference of the per-stage
# cost in the direction that favours TDD. For each model j with performance
# rank q_j (Opus 5.5 = 0, Sonnet 5.5 = 1, Haiku 5.5 = 2) the primary model of
# 2.1 is fitted on that model's trials only, giving gamma^m_j (m in tok,
# time); lambda^m is the weighted least squares slope of gamma^m_j on q_j,
# and its 95% interval comes from a bootstrap that resamples pairs
# independently within each model. The direction of the hypothesis is
# lambda < 0. Exploratory: no p values, not part of Holm's procedure of 2.4.
#
# Input: one cost TSV of harness/cmd/dataset per model (pair, trial, group,
# type, stage, metric, cost, cens); the token cost of each model is already
# priced with that model's price list.

source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "inference.R"))

# The weighted least squares slope of y on x with weights w; NA when fewer
# than two distinct x carry weight.
wls_slope <- function(x, y, w) {
  ok <- is.finite(x) & is.finite(y) & is.finite(w) & w > 0
  x <- x[ok]; y <- y[ok]; w <- w[ok]
  if (length(unique(x)) < 2) return(NA_real_)
  xb <- sum(w * x) / sum(w)
  yb <- sum(w * y) / sum(w)
  sum(w * (x - xb) * (y - yb)) / sum(w * (x - xb)^2)
}

# The gamma of the primary model (2.1) for one model's data, NA when no
# fit converges.
fit_gamma <- function(d) unname(estimate(d)[["group"]])

# The delta of the primary model (2.1) for one model's data, for the
# exploratory version of lambda on delta that sets the owner's prediction
# (docs/predictions-before-opening.md) beside the registered lambda on gamma
# (DR-134). No verdict is written for it.
fit_delta <- function(d) unname(estimate(d)[["group_l"]])

# For one metric: the point estimate of gamma per model and B_boot pair
# bootstrap replicates of it. tsvs is a list of cost TSVs, qs their ranks.
# The random stream is set once (set.seed(seed + 1), the bootstrap seed of
# the primary analysis, formal-plan.md 7) and the models are bootstrapped one
# after another in increasing q, so their replicates are independent draws;
# replicate b of every model is reused for replicate b of lambda. A model
# whose point estimate is NA is not bootstrapped (a column of NA). fit and
# resample are arguments for the checks only.
model_gammas <- function(tsvs, qs, metric, B_boot = 1000, seed = 1, stages = first_stage:last_stage, center = mean(log(stages)),
                         milestones = get("milestones", envir = globalenv()), fit = fit_gamma, resample = resample_pairs) {
  o <- order(qs)
  ds <- lapply(tsvs, primary_data, metric = metric, stages = stages, center = center, milestones = milestones)
  est <- vapply(ds, fit, numeric(1))
  boot <- matrix(NA_real_, B_boot, length(tsvs))
  set.seed(seed + 1)
  for (j in o) {
    if (is.na(est[j])) next
    boot[, j] <- vapply(seq_len(B_boot), function(b) fit(resample(ds[[j]])), numeric(1))
  }
  ci <- if (B_boot > 0) percentile_interval(boot) else matrix(NA_real_, 2, length(tsvs))
  # The variance of gamma_hat_j is the variance of its bootstrap replicates
  # (non-converged replicates left out); its inverse is the weight of model j.
  v <- apply(boot, 2, function(x) if (sum(is.finite(x)) >= 2) var(x, na.rm = TRUE) else NA_real_)
  tab <- data.frame(q = qs, metric = metric, gamma = est, lo = unname(ci[1, ]), hi = unname(ci[2, ]), var = v,
                    boot_used = colSums(is.finite(boot)), pairs = vapply(ds, function(d) length(unique(d$pair)), numeric(1)),
                    stringsAsFactors = FALSE)
  list(table = tab[o, ], boot = boot[, o, drop = FALSE])
}

# lambda for one metric from the result of model_gammas. A model enters
# when its gamma and a positive variance are defined; with fewer than two
# such models (or one rank only) lambda is NA. The weights 1 / var_j are
# fixed at those of the point estimate for every replicate. A replicate in
# which the fit of any entered model failed (NA) is dropped and counted.
lambda_from_gammas <- function(g, level = 0.95) {
  t <- g$table
  inn <- is.finite(t$gamma) & is.finite(t$var) & t$var > 0
  B <- nrow(g$boot)
  row <- data.frame(metric = t$metric[1], lambda = NA_real_, lo = NA_real_, hi = NA_real_, models = sum(inn),
                    B_used = 0L, dropped = B, stringsAsFactors = FALSE)
  if (sum(inn) < 2 || length(unique(t$q[inn])) < 2) return(row)
  w <- 1 / t$var[inn]
  row$lambda <- wls_slope(t$q[inn], t$gamma[inn], w)
  bs <- g$boot[, inn, drop = FALSE]
  keep <- rowSums(!is.finite(bs)) == 0
  reps <- vapply(which(keep), function(b) wls_slope(t$q[inn], bs[b, ], w), numeric(1))
  row$B_used <- length(reps)
  row$dropped <- B - length(reps)
  if (length(reps) > 0) {
    a <- (1 - level) / 2
    ci <- quantile(reps, c(a, 1 - a), names = FALSE)
    row$lo <- ci[1]; row$hi <- ci[2]
  }
  row
}

# The verdict of 2.7 step 3 from the interval of lambda.
lambda_verdict <- function(lo, hi) {
  if (is.na(lo) || is.na(hi)) return("not estimated")
  if (hi < 0) return("consistent")
  if (lo > 0) return("opposite")
  "undecided"
}

# Both tables for every metric (2.7): the gamma of each model and lambda.
lambda_table <- function(tsvs, qs, metrics = c("tok", "time"), B_boot = 1000, seed = 1, ...) {
  if (length(tsvs) < 2 || length(tsvs) != length(qs) || anyDuplicated(qs)) stop("give at least two models with distinct ranks q")
  gs <- lapply(metrics, function(m) model_gammas(tsvs, qs, m, B_boot = B_boot, seed = seed, ...))
  lam <- do.call(rbind, lapply(gs, lambda_from_gammas))
  lam$statement <- mapply(lambda_verdict, lam$lo, lam$hi, USE.NAMES = FALSE)
  list(gamma = do.call(rbind, lapply(gs, `[[`, "table")), lambda = lam)
}

# The sentence of 2.7 for one row of the lambda table.
lambda_statement <- function(row) {
  label <- c(tok = "トークン", time = "時間")[[row$metric]]
  if (is.na(row$lambda) || is.na(row$lo)) {
    return(sprintf("段階内コスト（%s）の λ は推定できなかった（γ を推定できたモデルが %d 個）。探索的な分析である。", label, row$models))
  }
  verdict <- switch(lambda_verdict(row$lo, row$hi),
                    consistent = "区間の上端が 0 未満であり、仮説と整合する",
                    opposite = "区間の下端が 0 より大きく、仮説と逆向きである",
                    undecided = "区間が 0 を含み、判断できない")
  sprintf("段階内コスト（%s）の γ のモデルの性能の順位に対する傾き λ は %s（95%% 区間 [%s, %s]、モデル %d 個、ブートストラップ %d 回のうち推定に失敗した %d 回を除外）で、%s。探索的な分析である。",
          label, formatC(row$lambda, format = "f", digits = 3), formatC(row$lo, format = "f", digits = 3), formatC(row$hi, format = "f", digits = 3),
          row$models, row$B_used + row$dropped, row$dropped, verdict)
}
