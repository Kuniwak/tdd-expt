# Primary model of formal-plan.md 2.1, fitted by exact maximum likelihood on
# TMB (DR-088). The likelihood is in model.cpp.
#
# Data: one row per (trial, stage) with columns
#   pair, trial, group (1 = T, 0 = C), type ("a", "b", "c"), stage,
#   y (log per-stage cost; for a truncated stage, log of its lower bound),
#   cens (1 when the stage is right-censored, which can only be the trial's last row).

library(TMB)

model_dir <- if (nzchar(Sys.getenv("ANALYSIS_DIR"))) Sys.getenv("ANALYSIS_DIR") else "."
local({
  src <- file.path(model_dir, "model.cpp")
  lib <- file.path(tempdir(), "model")
  file.copy(src, paste0(lib, ".cpp"), overwrite = TRUE)
  invisible(capture.output(compile(paste0(lib, ".cpp"), flags = "-O2")))
  dyn.load(dynlib(lib))
})

source(file.path(model_dir, "stages.R"))
log_stage_mean <- mean(log(first_stage:last_stage))

# Gauss-Legendre nodes and weights on [0, 1] (Golub-Welsch).
gauss_legendre <- function(n) {
  i <- seq_len(n - 1)
  b <- i / sqrt(4 * i^2 - 1)
  J <- matrix(0, n, n)
  J[cbind(i, i + 1)] <- b
  J[cbind(i + 1, i)] <- b
  e <- eigen(J, symmetric = TRUE)
  list(x = (rev(e$values) + 1) / 2, w = rev(e$vectors[1, ]^2))
}
gl <- gauss_legendre(64)

# Components in the order formal-plan.md 2.1 drops them when the fit fails.
full_flags <- c(use_ar = 1, use_slope = 1, use_pair = 1, use_int = 1)
drop_order <- c("use_ar", "use_slope", "use_pair", "use_int")

# The milestones (stages.R) get a common fixed effect. Data may carry its
# own milestone column: the pilot's stage 5 is a temporary milestone (G23,
# G37).

# l_k is centred on the mean of log k over the model's stages: 4..43 by
# default; data may carry its own centre in a column center (the model on
# stages 2..43 of formal-plan.md 2.6).
# Data may carry a column form: "linear" puts the stage number k itself in
# place of log k (the sensitivity analysis of the functional form in
# formal-plan.md 2.6, DR-111); its default centre is then the mean of k over
# 4..43. The covariate of the random slope follows the same form.
stage_covariate <- function(stage, center, form = "log") (if (form == "linear") stage else log(stage)) - center

design <- function(d) {
  form <- if ("form" %in% names(d)) d$form[1] else "log"
  center <- if ("center" %in% names(d)) d$center[1] else if (form == "linear") mean(first_stage:last_stage) else log_stage_mean
  l <- stage_covariate(d$stage, center, form)
  X <- cbind(
    intercept = 1, l = l, group = d$group, group_l = d$group * l,
    type_b = as.numeric(d$type == "b"), type_c = as.numeric(d$type == "c"),
    milestone = if ("milestone" %in% names(d)) as.numeric(d$milestone) else as.numeric(d$stage %in% milestones)
  )
  list(X = X, l = l)
}

prepare <- function(d) {
  d <- d[order(d$pair, d$trial, d$stage), ]
  if (any(tapply(seq_len(nrow(d)), d$trial, function(i) any(d$cens[i][-length(i)] == 1)))) {
    stop("only the last stage of a trial may be censored")
  }
  pair_id <- as.integer(factor(d$pair, levels = unique(d$pair)))
  starts <- which(!duplicated(pair_id)) - 1L
  lens <- as.integer(table(factor(pair_id, levels = unique(pair_id))))
  dm <- design(d)
  # Columns that are zero in every row (no trial of a request type, or the
  # group columns of pooled data without group terms) cannot be estimated.
  X <- dm$X[, colnames(dm$X) == "intercept" | colSums(dm$X != 0) > 0, drop = FALSE]
  # A covariate column that the columns before it already span (every pair
  # of one request type) cannot be estimated either; the group columns are
  # never dropped.
  keep <- logical(ncol(X))
  for (j in seq_len(ncol(X))) {
    keep[j] <- colnames(X)[j] %in% c("intercept", "l", "group", "group_l") ||
      qr(X[, c(which(keep), j), drop = FALSE])$rank > sum(keep)
  }
  X <- X[, keep, drop = FALSE]
  list(d = d, X = X, l = dm$l, trial = as.integer(factor(d$trial, levels = unique(d$trial))) - 1L,
       pair_start = as.integer(starts), pair_len = lens)
}

fit_model <- function(d, flags = full_flags, prepared = prepare(d)) {
  p <- prepared
  data <- c(list(y = p$d$y, cens = as.integer(p$d$cens), X = p$X, l = p$l, stage = as.integer(p$d$stage),
                 trial = p$trial, pair_start = p$pair_start, pair_len = p$pair_len,
                 gl_x = gl$x, gl_w = gl$w), as.list(as.integer(flags)) |> setNames(names(flags)))
  ols <- lm.fit(p$X, p$d$y)
  sd0 <- sd(ols$residuals)
  pars <- list(beta = unname(ols$coefficients), log_sv = log(sd0 / 3), log_su0 = log(sd0 / 2),
               log_su1 = log(sd0 / 4), z_rho = 0, log_se = log(sd0 / 2), z_phi = 0.2)
  map <- list()
  if (!flags[["use_pair"]]) map$log_sv <- factor(NA)
  if (!flags[["use_int"]]) map$log_su0 <- factor(NA)
  if (!flags[["use_slope"]]) map$log_su1 <- factor(NA)
  if (!(flags[["use_int"]] && flags[["use_slope"]])) map$z_rho <- factor(NA)
  if (!flags[["use_ar"]]) map$z_phi <- factor(NA)
  obj <- MakeADFun(data, pars, map = map, DLL = "model", silent = TRUE)
  opt <- tryCatch(nlminb(obj$par, obj$fn, obj$gr, control = list(iter.max = 1000, eval.max = 2000)),
                  error = function(e) NULL)
  if (is.null(opt)) return(list(converged = FALSE, flags = flags))
  rep <- tryCatch(sdreport(obj), error = function(e) NULL)
  converged <- opt$convergence == 0 && !is.null(rep) && isTRUE(rep$pdHess)
  beta <- opt$par[names(opt$par) == "beta"]
  names(beta) <- colnames(p$X)
  se <- if (!is.null(rep)) sqrt(diag(rep$cov.fixed))[names(rep$par.fixed) == "beta"] else rep(NA, length(beta))
  names(se) <- colnames(p$X)
  # The covariance of the fixed effects, for quantities that combine them
  # (the extrapolation E of DR-140).
  vcov <- if (!is.null(rep)) { i <- names(rep$par.fixed) == "beta"; v <- rep$cov.fixed[i, i, drop = FALSE]; dimnames(v) <- list(colnames(p$X), colnames(p$X)); v } else NULL
  list(converged = converged, flags = flags, beta = beta, se = se, vcov = vcov, loglik = -opt$objective, par = opt$par)
}

# Fits the full model and, while it does not converge, drops components in
# the order of formal-plan.md 2.1. Returns NULL when nothing converges.
fit_simplified <- function(d) {
  prepared <- prepare(d)
  flags <- full_flags
  for (i in 0:length(drop_order)) {
    if (i > 0) flags[[drop_order[i]]] <- 0
    if (!flags[["use_int"]] && !flags[["use_pair"]] && !flags[["use_slope"]]) {
      # Fixed effects only, with AR off: still a censored regression.
    }
    f <- fit_model(d, flags, prepared)
    if (isTRUE(f$converged)) return(f)
  }
  NULL
}

# Simulates data from the model, truncating a trial at the first stage whose
# value exceeds cap (the value is then censored at the cap).
# center and milestones are those of the stage plan (stages.R); by default
# those of stages 4..43, whatever stages are simulated.
simulate_data <- function(n_pairs, beta, sv, su0, su1, rho, se, phi, cap = Inf, stages = first_stage:last_stage,
                          center = log_stage_mean, milestones = get("milestones", envir = globalenv()), seed = 1, form = "log") {
  set.seed(seed)
  rows <- list()
  types <- sample(c("a", "b", "c"), n_pairs, replace = TRUE, prob = c(0.5, 0.26, 0.24))
  for (p in seq_len(n_pairs)) {
    v <- rnorm(1, 0, sv)
    for (g in c(1, 0)) {
      tr <- sprintf("%d-%d", p, g)
      u <- MASS_mvrnorm(c(0, 0), matrix(c(su0^2, rho * su0 * su1, rho * su0 * su1, su1^2), 2))
      e <- numeric(length(stages))
      e[1] <- rnorm(1, 0, se)
      for (k in seq_along(stages)[-1]) e[k] <- phi * e[k - 1] + rnorm(1, 0, se * sqrt(1 - phi^2))
      d <- data.frame(pair = p, trial = tr, group = g, type = types[p], stage = stages, center = center,
                      milestone = as.numeric(stages %in% milestones), form = form)
      dm <- design(d)
      y <- drop(dm$X %*% beta) + v + u[1] + u[2] * dm$l + e
      cens <- integer(length(y))
      over <- which(y >= cap)
      if (length(over) > 0) {
        j <- over[1]
        y <- y[seq_len(j)]; y[j] <- cap; cens <- c(integer(j - 1), 1L)
        d <- d[seq_len(j), ]
      }
      d$y <- y; d$cens <- cens
      rows[[length(rows) + 1]] <- d
    }
  }
  do.call(rbind, rows)
}

MASS_mvrnorm <- function(mu, S) {
  drop(mu + t(chol(S + diag(1e-12, nrow(S)))) %*% rnorm(length(mu)))
}
