# Inference for the primary hypotheses (formal-plan.md 2.3, 2.4, 4.1):
# studentized permutation tests within pairs, pair bootstrap standard errors
# and percentile intervals, and Holm's procedure.
#
# Input: the TSV of harness/cmd/dataset (pair, trial, group, type, stage,
# metric, cost, cens).

source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "model.R"))

# Rows of one metric for the primary model: stages first_stage..n, log cost,
# with l_k centred on center (the mean of log k over the stages unless
# given) and the milestones of the stage plan (stages.R, G75). form
# "linear" uses k itself in place of log k (2.6, DR-111); center is then on
# the scale of k. A stage truncated at a cost of 0 is left out (G141).
primary_data <- function(tsv, metric, stages = first_stage:last_stage, center = mean(log(stages)), milestones = get("milestones", envir = globalenv()),
                         form = "log") {
  d <- informative_rows(tsv[tsv$metric == metric & tsv$stage %in% stages, ])
  data.frame(pair = as.character(d$pair), trial = as.character(d$trial), group = d$group, type = d$type,
             stage = d$stage, y = log(d$cost), cens = d$cens, center = rep(center, nrow(d)),
             milestone = as.numeric(d$stage %in% milestones), form = rep(form, nrow(d)))
}

# The estimates of gamma and delta, or NA when nothing converges (2.1).
estimate <- function(d) {
  na <- c(group = NA_real_, group_l = NA_real_, se_group = NA_real_, se_group_l = NA_real_, cov_group = NA_real_)
  # Without a row of one group (a pair bootstrap that drew only pairs whose T
  # trial ended early), the group columns are dropped from the design and
  # gamma and delta are not estimable (G159).
  if (length(unique(d$group)) < 2) return(na)
  f <- fit_simplified(d)
  if (is.null(f)) return(na)
  c(f$beta[c("group", "group_l")], se_group = f$se[["group"]], se_group_l = f$se[["group_l"]],
    cov_group = if (is.null(f$vcov)) NA_real_ else f$vcov["group", "group_l"])
}

# Resamples pairs with replacement; a pair drawn twice gets distinct ids.
resample_pairs <- function(d) {
  pairs <- unique(d$pair)
  drawn <- sample(pairs, length(pairs), replace = TRUE)
  do.call(rbind, lapply(seq_along(drawn), function(i) {
    s <- d[d$pair == drawn[i], ]
    s$pair <- paste0(s$pair, "#", i)
    s$trial <- paste0(s$trial, "#", i)
    s
  }))
}

# Pair bootstrap: the estimates of each replicate (rows), non-converged as NA.
bootstrap <- function(d, B = 1000) {
  t(vapply(seq_len(B), function(b) estimate(resample_pairs(d))[c("group", "group_l")], numeric(2)))
}

# The studentized statistics z = estimate / se for gamma and delta. se is the
# model's (se = "model", the fallback of 2.3 when the computation would exceed
# 24 hours, which G24 adopts) or the bootstrap standard deviation (se = "boot").
statistics <- function(d, se = c("model", "boot"), B_boot = 1000) {
  se <- match.arg(se)
  e <- estimate(d)
  if (anyNA(e[c("group", "group_l")])) return(list(est = e, z = c(Inf, Inf), boot = NULL))
  if (se == "boot") {
    bs <- bootstrap(d, B_boot)
    s <- apply(bs, 2, sd, na.rm = TRUE)
    return(list(est = e, z = e[c("group", "group_l")] / s, se = s, boot = bs))
  }
  s <- e[c("se_group", "se_group_l")]
  list(est = e, z = unname(e[c("group", "group_l")] / s), se = s, boot = NULL)
}

# Swaps the group labels of both trials of each pair with probability 1/2;
# the request type stays (2.3, step 2).
permute_groups <- function(d) {
  pairs <- unique(d$pair)
  flip <- pairs[runif(length(pairs)) < 0.5]
  d$group <- ifelse(d$pair %in% flip, 1 - d$group, d$group)
  d
}

# Swaps the group labels of the pairs flagged in flip.
flip_groups <- function(d, flip) {
  d$group <- ifelse(d$pair %in% flip, 1 - d$group, d$group)
  d
}

# Studentized permutation test (2.3). With at most B_perm distinct
# relabelings (2^|P| <= B_perm), every relabeling is used once and the p
# value is exact (assumptions-goal2.md G24); otherwise B_perm random
# relabelings and p = (b + 1) / (B_perm + 1). Returns the observed
# statistics, the p values for gamma and delta, and the elapsed seconds.
permutation_test <- function(d, B_perm = 2000, se = "model", B_boot = 1000, seed = 1) {
  set.seed(seed)
  start <- proc.time()[["elapsed"]]
  obs <- statistics(d, se, B_boot)
  pairs <- unique(d$pair)
  count <- function(z) { z[is.na(z)] <- Inf; abs(z) >= abs(obs$z) } # a non-converged fit counts against the hypothesis
  if (2^length(pairs) <= B_perm) {
    b <- c(0, 0)
    for (m in 0:(2^length(pairs) - 1)) {
      flip <- pairs[bitwAnd(m, bitwShiftL(1L, seq_along(pairs) - 1L)) != 0]
      b <- b + count(statistics(flip_groups(d, flip), se, B_boot)$z)
    }
    return(list(observed = obs, p = b / 2^length(pairs), exact = TRUE, seconds = proc.time()[["elapsed"]] - start))
  }
  b <- c(0, 0)
  for (i in seq_len(B_perm)) b <- b + count(statistics(permute_groups(d), se, B_boot)$z)
  list(observed = obs, p = (b + 1) / (B_perm + 1), exact = FALSE, seconds = proc.time()[["elapsed"]] - start)
}

# Percentile interval of the bootstrap replicates (4.1).
percentile_interval <- function(boot, level = 0.95) {
  a <- (1 - level) / 2
  apply(boot, 2, quantile, probs = c(a, 1 - a), na.rm = TRUE)
}

# Holm's procedure at level alpha (2.4): which hypotheses are rejected.
holm <- function(p, alpha = 0.05) {
  o <- order(p)
  rejected <- logical(length(p))
  for (i in seq_along(o)) {
    if (p[o[i]] <= alpha / (length(p) - i + 1)) rejected[o[i]] <- TRUE else break
  }
  setNames(rejected, names(p))
}
