# Secondary outcomes of formal-plan.md 2.6, all exploratory and without a
# correction for multiplicity (assumption G72):
#
#   stage 1 ratio (the instruction's initial cost, DR-081), with the p value
#     of a within-pair permutation test;
#   start-up ratio (stages 1..3, DR-084);
#   the primary model on stages 2..n, on the token cost without cache writes
#     (DR-067) and without cache reads (4.2, condition 2);
#   the final cumulative cost ratio C_T(n) / C_C(n) (a truncated trial at its
#     lower bound; for condition 3 of 4.2, tipped against the direction
#     judged: DR-110, G72 (b));
#   completion and the stage reached;
#   the truncation sensitivity analysis (stages after the truncation at the
#     cap B^m_k);
#   the time with the person's time c^h = c^time + h f_r(k), re-truncated at
#     the caps B^h_k (h in 0, 2, 5, 15 minutes);
#   variation: the group variances of the trial random effects, the
#     between-trial SD at the stage nearest l_k = 0, the top 10% of the
#     cumulative cost, with permutation p values of the ratios;
#   the token cost by kind and the send-backs f_r(k), per stage and over
#     the trial;
#   the residual defect rate (DR-074);
#   interventions and usage-limit stops;
#   the sensitivity analyses of the functional form (DR-111): the model
#     with k in place of l_k and the model on stages 20..n, with pair
#     bootstrap intervals and no p values;
#   the pair bootstrap standard errors of the effects (se_effect of
#     primary_metric).
#
# They are shown as DR-102 shows the design metrics: the within-pair
# difference (log(T / C) for costs, log((T + 1) / (C + 1)) for counts,
# T - C for shares and stages), every pair as a point, the course over the
# stages, and the median with a pair bootstrap 95% interval. The stage-end
# disagreement rate and its old inputs (regression) are in prior.R.
#
# Input: the TSV of harness/cmd/dataset; the caps of harness/cmd/caps -table.

source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "primary.R"))
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "design.R"))

breakdown_metrics <- c("tok_nocw", "tok_nocr", "tok_input", "tok_output", "tok_cache_read", "tok_cache_write")

# How the within-pair difference of each per-stage value is taken (G49).
stage_kinds <- c(
  tok = "ratio", time = "ratio", tok_nocw = "ratio", tok_nocr = "ratio",
  tok_input = "ratio", tok_output = "ratio", tok_cache_read = "ratio", tok_cache_write = "ratio",
  sendbacks = "count", cum_tok = "ratio", cum_time = "ratio", cum_sendbacks = "count"
)

# ... and of each per-trial value.
trial_kinds <- c(
  stage1_tok = "ratio", stage1_time = "ratio", startup_tok = "ratio", startup_time = "ratio",
  final_tok = "ratio", final_time = "ratio",
  setNames(rep("ratio", length(breakdown_metrics)), paste0("final_", breakdown_metrics)),
  reached = "diff", completed = "diff", sendbacks_total = "count",
  interventions = "count", usage_limits = "count", residual = "diff"
)

key_of <- function(d) paste(d$trial, d$stage)

# One row per trial and stage with every metric as a column and the
# cumulative cost and send-backs up to the stage.
stage_frame <- function(tsv) {
  base <- tsv[tsv$metric == "tok", c("pair", "trial", "group", "type", "stage", "cens", "sendbacks")]
  for (m in intersect(c("tok", "time", breakdown_metrics), unique(tsv$metric))) {
    s <- tsv[tsv$metric == m, ]
    base[[m]] <- s$cost[match(key_of(base), key_of(s))]
  }
  base <- base[order(base$trial, base$stage), ]
  for (v in c("tok", "time", "sendbacks")) base[[paste0("cum_", v)]] <- ave(base[[v]], base$trial, FUN = cumsum)
  rownames(base) <- NULL
  base
}

# The stages a trial completed: the per-stage tables compare no truncated
# stage (3.7, G72, G166).
completed_stages <- function(sf) sf[sf$cens == 0, , drop = FALSE]

# One row per trial: the stage 1, start-up (stages 1..3) and final costs
# (every stage observed; a truncated trial's sum is a lower bound), the stage
# reached, completion (reached stage n, truncated there or not: plan 2.6,
# the addendum to G72), and the trial's counts. *_bound
# marks a sum that is a lower bound.
trial_frame <- function(tsv, n = last_stage) {
  sf <- stage_frame(tsv)
  first <- function(x) x[1]
  rows <- lapply(split(seq_len(nrow(sf)), sf$trial), function(i) {
    s <- sf[i, ]
    t <- tsv[tsv$trial == s$trial[1] & tsv$metric == "tok", ]
    truncated <- any(s$cens == 1)
    out <- data.frame(pair = as.character(s$pair[1]), type = s$type[1], group = s$group[1], trial = s$trial[1],
                      reached = max(t$reached), completed = as.integer(max(t$reached) >= n),
                      truncated = truncated, stringsAsFactors = FALSE)
    for (m in c("tok", "time")) {
      out[[paste0("stage1_", m)]] <- if (1 %in% s$stage) s[[m]][s$stage == 1] else NA_real_
      out[[paste0("startup_", m)]] <- if (1 %in% s$stage) sum(s[[m]][s$stage <= 3]) else NA_real_
    }
    for (m in intersect(c("tok", "time", breakdown_metrics), names(s))) out[[paste0("final_", m)]] <- sum(s[[m]])
    out$stage1_bound <- truncated && max(s$stage) == 1
    out$startup_bound <- truncated && max(s$stage) <= 3
    out$final_bound <- truncated
    out$sendbacks_total <- sum(s$sendbacks)
    out$interventions <- first(t$interventions)
    out$usage_limits <- first(t$usage_limits)
    out$residual <- first(t$residual)
    out
  })
  out <- do.call(rbind, rows)
  rownames(out) <- NULL
  out
}

# Every pair's T, C and difference of each per-trial value; bound is TRUE
# when either side is a lower bound.
trial_pairs <- function(tf, kinds = trial_kinds) {
  out <- list()
  for (p in unique(tf$pair)) {
    t <- tf[tf$pair == p & tf$group == 1, ]; c <- tf[tf$pair == p & tf$group == 0, ]
    if (nrow(t) != 1 || nrow(c) != 1) next
    for (m in intersect(names(kinds), names(tf))) {
      b <- sub("_.*$", "", m)
      bound <- if (b %in% c("stage1", "startup", "final")) isTRUE(t[[paste0(b, "_bound")]] || c[[paste0(b, "_bound")]]) else FALSE
      out[[length(out) + 1]] <- data.frame(pair = p, type = t$type, metric = m, T = t[[m]], C = c[[m]],
                                           diff = pair_diff(t[[m]], c[[m]], kinds[[m]]), bound = bound, stringsAsFactors = FALSE)
    }
  }
  do.call(rbind, out)
}

# Studentized permutation test of a within-pair difference (formal-plan.md
# 2.3 applied to the paired differences, assumption G72): relabelling a pair
# flips the sign of its difference; the statistic is mean / (sd / sqrt(n)).
# Every relabelling once when 2^n <= B_perm (p = b / 2^n), otherwise B_perm
# random ones (p = (b + 1) / (B_perm + 1)). An undefined statistic (all
# differences 0 after the flip) counts against the hypothesis.
sign_flip_test <- function(d, B_perm = 2000, seed = 1) {
  d <- d[!is.na(d)]
  n <- length(d)
  if (n < 2) return(NA_real_)
  stat <- function(x) { s <- sd(x); if (s == 0) { if (mean(x) == 0) NA_real_ else sign(mean(x)) * Inf } else mean(x) / (s / sqrt(n)) }
  obs <- stat(d)
  if (is.na(obs)) return(1)
  count <- function(z) is.na(z) || abs(z) >= abs(obs)
  set.seed(seed)
  if (2^n <= B_perm) {
    b <- 0
    for (m in 0:(2^n - 1)) {
      s <- ifelse(bitwAnd(m, bitwShiftL(1L, seq_len(n) - 1L)) != 0, -1, 1)
      b <- b + count(stat(s * d))
    }
    return(b / 2^n)
  }
  b <- 0
  for (i in seq_len(B_perm)) b <- b + count(stat(sample(c(-1, 1), n, replace = TRUE) * d))
  (b + 1) / (B_perm + 1)
}

# The mean of the differences and its pair bootstrap percentile interval,
# for completion (a difference of rates).
mean_interval <- function(x, B = 1000, level = 0.95) {
  x <- x[!is.na(x)]
  if (length(x) == 0) return(c(n = 0, median = NA, lo = NA, hi = NA))
  boot <- vapply(seq_len(B), function(b) mean(sample(x, length(x), replace = TRUE)), numeric(1))
  q <- quantile(boot, c((1 - level) / 2, (1 + level) / 2), names = FALSE)
  c(n = length(x), median = mean(x), lo = q[1], hi = q[2])
}

# The table of the per-trial values: per metric the pairs used, the median
# of the differences (the mean for completion) with its pair bootstrap
# interval, the pairs with a lower bound, and for the stage 1 ratio the p
# value of sign_flip_test.
trial_summary <- function(tp, B = 1000, B_perm = 2000, seed = 1, kinds = trial_kinds) {
  set.seed(seed)
  out <- lapply(intersect(names(kinds), unique(tp$metric)), function(m) {
    s <- tp[tp$metric == m, ]
    mean_stat <- m == "completed"
    r <- if (mean_stat) mean_interval(s$diff, B) else median_interval(s$diff, B)
    p <- if (m %in% c("stage1_tok", "stage1_time")) sign_flip_test(s$diff, B_perm, seed) else NA_real_
    data.frame(metric = m, kind = kinds[[m]], stat = if (mean_stat) "mean" else "median", n = r[["n"]],
               estimate = r[["median"]], lo = r[["lo"]], hi = r[["hi"]], bound = sum(s$bound[!is.na(s$diff)]), p = p,
               stringsAsFactors = FALSE)
  })
  do.call(rbind, out)
}

# Each group's distribution of the per-trial values: trials, median,
# quartiles, and for completion the share.
trial_groups <- function(tf, metrics = intersect(names(trial_kinds), names(tf))) {
  out <- list()
  for (g in c(1, 0)) for (m in metrics) {
    x <- tf[[m]][tf$group == g]; x <- x[!is.na(x)]
    out[[length(out) + 1]] <- data.frame(group = if (g == 1) "T" else "C", metric = m, n = length(x),
      mean = if (length(x)) mean(x) else NA_real_, median = if (length(x)) median(x) else NA_real_,
      q1 = if (length(x)) quantile(x, 0.25, names = FALSE) else NA_real_, q3 = if (length(x)) quantile(x, 0.75, names = FALSE) else NA_real_,
      stringsAsFactors = FALSE)
  }
  do.call(rbind, out)
}

# How many trials of each group reached each stage.
reached_table <- function(tf) {
  out <- aggregate(list(trials = rep(1L, nrow(tf))), by = list(group = ifelse(tf$group == 1, "T", "C"), reached = tf$reached), FUN = sum)
  out[order(out$group, out$reached), ]
}

# ---- the sentence of 4.2 ----

# The final cumulative cost ratio C_T(n) / C_C(n) of metric ("tok" or
# "time") for condition 3 of 4.2: the exponential of the median of the
# pairs' log ratios, with a truncated trial tipped against the direction
# judged (DR-110, G72 (b)). For "better" a pair whose T trial was truncated
# counts as an infinite ratio; for "worse" a pair whose C trial was
# truncated counts as a ratio of 0. Any other truncated trial stays at its
# lower bound, which already tips the ratio against the direction. The
# ratio reported in 2.6 (trial_summary) is not tipped.
payback_ratio <- function(tf, metric, direction = c("better", "worse")) {
  direction <- match.arg(direction)
  col <- paste0("final_", metric)
  d <- numeric()
  for (p in unique(tf$pair)) {
    t <- tf[tf$pair == p & tf$group == 1, ]; c <- tf[tf$pair == p & tf$group == 0, ]
    if (nrow(t) != 1 || nrow(c) != 1) next
    d <- c(d, if (direction == "better" && isTRUE(t$truncated)) Inf
              else if (direction == "worse" && isTRUE(c$truncated)) -Inf
              else log(t[[col]] / c[[col]]))
  }
  d <- d[!is.na(d)]
  if (length(d) == 0) return(NA_real_)
  exp(median(d))
}

# The conditions of 4.2 in both directions: a row per direction and
# condition with whether it is met, the value it looks at, and its role
# (DR-140): condition 1, D+ or D-, is the claim; conditions 2 and 3 are
# exploratory values attached to it. primary is the
# table of primary_table (or primary.tsv), models that of secondary_models
# (its "tok_nocr" rows), tf that of trial_frame. Condition 3 has a row per
# rejected metric of condition 1 ("3 tok", "3 time").
design_conditions <- function(primary, models, tf) {
  d <- primary[primary$param == "delta", ]
  nocr <- models$estimate[models$analysis == "tok_nocr" & models$param == "delta"]
  nocr <- if (length(nocr) == 1) nocr else NA_real_
  rej <- d$rejected %in% TRUE
  out <- list()
  for (direction in c("better", "worse")) {
    sgn <- if (direction == "better") -1 else 1
    ok <- function(x, strict) !is.na(x) && (if (strict) sgn * x > 0 else sgn * x >= 0)
    c1 <- any(rej) && all(vapply(d$estimate[rej], ok, logical(1), strict = TRUE)) && all(vapply(d$estimate[!rej], ok, logical(1), strict = FALSE))
    out[[length(out) + 1]] <- data.frame(direction = direction, condition = "1", met = c1, value = NA_real_, role = "claim", stringsAsFactors = FALSE)
    out[[length(out) + 1]] <- data.frame(direction = direction, condition = "2", met = ok(nocr, TRUE), value = nocr, role = "exploratory", stringsAsFactors = FALSE)
    for (m in d$metric[rej]) {
      r <- payback_ratio(tf, m, direction)
      out[[length(out) + 1]] <- data.frame(direction = direction, condition = paste("3", m), met = ok(log(r), TRUE), value = r, role = "exploratory", stringsAsFactors = FALSE)
    }
  }
  res <- do.call(rbind, out)
  rownames(res) <- NULL
  res
}

# The sentence of 4.2 as DR-140 revised it: written when D+ (or D-) holds,
# condition 1; the values of conditions 2 and 3 follow it as exploratory
# values. Otherwise one line saying it is not written.
design_statement <- function(primary, models, tf, n = last_stage) {
  conds <- design_conditions(primary, models, tf)
  holds <- function(direction) all(conds$met[conds$direction == direction & conds$role == "claim"])
  definition <- "ここで設計とは、トップレベル仕様をコンポーネント仕様に分割するプロセスとその成果物（テストを含む）を指し、より良いとは、未来にわたって開発コストを低く抑えられること（1.1 節の P1）を指す。"
  observed <- function(what) sprintf("本実験では、JSDoc 型式パーサを %d 段階にわたって仕様を追加し続け、ハーネスが毎ターン反例を返して品質を揃えた条件のもとで、%sことを、その観測とした。", n, what)
  values <- function(direction) {
    r <- conds[conds$direction == direction & conds$role == "exploratory", ]
    nocr <- r$value[r$condition == "2"]
    pay <- r[startsWith(r$condition, "3 "), ]
    sprintf("探索的な値（主張の条件ではない）：キャッシュの読み出しを除いたトークンの δ̂ は %s、立ち上げを含めた最終段階の累積コストの比は %s。",
            if (length(nocr) && !is.na(nocr)) formatC(nocr, format = "f", digits = 3) else "推定できなかった",
            paste(sprintf("%s で %s", c(tok = "トークン", time = "時間")[sub("^3 ", "", pay$condition)], formatC(pay$value, format = "f", digits = 2)), collapse = "、"))
  }
  if (holds("better")) {
    return(c("TDD を指示すると、より良い設計になる。", definition,
             observed("段階内コストの群の差が、段階が進むほど TDD を指示した側に有利な向きへ動いた（D⁺）"), values("better")))
  }
  if (holds("worse")) {
    return(c("TDD を指示すると、より悪い設計になる。", definition,
             observed("段階内コストの群の差が、段階が進むほど指示しない側に有利な向きへ動いた（D⁻）"), values("worse")))
  }
  "設計について書かない（4.2 節、DR-140。D⁺ も D⁻ も成り立たない）。"
}

# ---- models ----

# The truncation sensitivity analysis (2.6): a truncated trial's stages
# after the truncation get the cost of their cap B^m_k, uncensored; the
# truncated stage keeps its lower bound, now uncensored (G72), unless the
# bound is 0: nothing was spent there, and it gets its cap too (G142). caps
# is the TSV of cmd/caps -table (stage, tok, time).
fill_truncated <- function(tsv, caps, n = last_stage, metrics = c("tok", "time")) {
  out <- list(tsv[!(tsv$metric %in% metrics), ])
  for (m in metrics) {
    d <- tsv[tsv$metric == m, ]
    add <- list()
    for (i in which(d$cens == 1)) {
      j <- d$stage[i]
      d$cens[i] <- 0
      if (d$cost[i] == 0) d$cost[i] <- caps[[m]][match(j, caps$stage)]
      if (j < n) {
        r <- d[rep(i, n - j), ]
        r$stage <- (j + 1):n
        r$cost <- caps[[m]][match(r$stage, caps$stage)]
        add[[length(add) + 1]] <- r
      }
    }
    out <- c(out, list(d), add)
  }
  res <- do.call(rbind, out)
  rownames(res) <- NULL
  res
}

# The time with the person's time (2.6, DR-070, DR-073): c^h = c^time +
# h * 60 * f_r(k) seconds, re-truncated at the caps B^h_k of cmd/caps
# -human-minutes h -table: at the first stage where c^h reaches its cap, the
# trial is truncated with the cap as its lower bound and the stages after it
# dropped. A trial truncated in the experiment stays truncated where it was
# unless c^h reaches a cap before (G72). Returns rows of metric "h<h>" with
# the counts in attributes.
human_data <- function(tsv, h, caps, n = last_stage) {
  d <- tsv[tsv$metric == "time" & tsv$stage <= n, ]
  d$cost <- d$cost + h * 60 * d$sendbacks
  d$metric <- paste0("h", h)
  kept <- 0L; post <- 0L
  rows <- lapply(split(d, d$trial), function(s) {
    s <- s[order(s$stage), ]
    cap <- caps$time[match(s$stage, caps$stage)]
    over <- which(!is.na(cap) & s$cost >= cap)
    real <- which(s$cens == 1)
    if (length(over) > 0 && (length(real) == 0 || over[1] < real[1])) {
      j <- over[1]
      s <- s[seq_len(j), ]
      s$cost[j] <- cap[j]; s$cens <- c(integer(j - 1), 1L)
      post <<- post + 1L
    } else if (length(real) > 0) kept <<- kept + 1L
    s
  })
  out <- do.call(rbind, rows)
  rownames(out) <- NULL
  attr(out, "kept_truncations") <- kept
  attr(out, "post_hoc_truncations") <- post
  out
}

# A row of the models table.
model_rows <- function(analysis, tab, extra = "") {
  tab$analysis <- analysis
  tab$note <- extra
  tab[, c("analysis", "metric", "param", "estimate", "lo", "hi", "se_effect", "p", "exact", "pairs", "note")]
}

# The model-based secondary outcomes: the primary model on stages 2..n, on
# tok_nocw and tok_nocr, the truncation sensitivity analysis (with caps)
# and the time with the person's time (human: a named list "<h>" = caps).
# p values are those of 2.3, unadjusted.
# plan is the stage plan (stages.R): its centre for stages first_stage..n,
# the mean of log k over 2..n for the model on stages 2..n, its milestones
# for both (G75).
secondary_models <- function(tsv, n = last_stage, caps = NULL, human = list(), B_perm = 2000, B_boot = 1000, se = "model", seed = 1,
                             plan = stage_plan(n, strict = FALSE)) {
  run <- function(data, metric, stages = first_stage:n) {
    center <- if (identical(stages, plan$stages)) plan$center else mean(log(stages))
    primary_metric(data, metric, B_perm = B_perm, B_boot = B_boot, se = se, seed = seed, stages = stages, center = center, milestones = plan$milestones)
  }
  out <- list()
  for (m in c("tok", "time")) out[[length(out) + 1]] <- model_rows("stages 2..n", run(tsv, m, 2:n))
  for (m in intersect(c("tok_nocw", "tok_nocr"), unique(tsv$metric))) out[[length(out) + 1]] <- model_rows(m, run(tsv, m))
  if (!is.null(caps)) {
    filled <- fill_truncated(tsv, caps, n)
    trunc <- length(unique(tsv$trial[tsv$cens == 1 & tsv$metric == "tok"]))
    for (m in c("tok", "time")) out[[length(out) + 1]] <- model_rows("truncation at the caps", run(filled, m), sprintf("%d truncated trials", trunc))
  }
  for (h in names(human)) {
    d <- human_data(tsv, as.numeric(h), human[[h]], n)
    note <- sprintf("h = %s min; truncations kept %d, added %d", h, attr(d, "kept_truncations"), attr(d, "post_hoc_truncations"))
    out[[length(out) + 1]] <- model_rows(paste0("person's time h = ", h), run(d, paste0("h", h)), note)
  }
  res <- do.call(rbind, out)
  rownames(res) <- NULL
  res
}

# ---- the functional form (DR-111) ----

# The first stage of the late comparison (DR-111). The cuts of 3.4 drop
# stages after the 28th only, so stage 20 is the same stage in every plan.
late_first_stage <- 20

# The two sensitivity analyses of the functional form of 2.1 (2.6, DR-111,
# assumption G84), for the stage plan plan (stages.R):
#   "linear k": the model of 2.1 with k - mean(k over 4..n) in place of l_k
#     (the random slope too); gamma, delta per stage, and the ratios T / C
#     at stages 4 and n, exp(gamma + delta (k - centre));
#   "late 20..n": the model of 2.1 on stages 20..n, l_k centred on the mean
#     of log k over 20..n; gamma, the ratio exp(gamma).
# Both keep the censoring, AR(1), random effects, milestones (those of the
# plan within the stages) and request types, and the simplification rule of
# 2.1. Intervals are pair bootstrap percentile intervals as in 4.1, with the
# seed of the primary intervals (seed + 1); no p values. ratio, ratio_lo,
# ratio_hi are the exponentials (for delta, the factor per stage).
# boot_failed counts the replicates that did not converge. dropped_T and
# dropped_C count, on the late rows, the trials of each group in the
# primary range (stages 4..n) that the late comparison leaves out because
# they end before stage 20 (truncated there; G84-5); NA on the other rows.
form_sensitivity <- function(tsv, plan, metrics = c("tok", "time"), B_boot = 1000, seed = 1) {
  one <- function(analysis, d, params, convert) {
    e <- if (nrow(d) == 0) c(group = NA, group_l = NA) else estimate(d)[c("group", "group_l")]
    boot <- NULL
    if (!anyNA(e)) { set.seed(seed + 1); boot <- bootstrap(d, B_boot) }
    est <- convert(matrix(e, 1))
    ci <- if (is.null(boot)) matrix(NA_real_, 2, length(params)) else percentile_interval(convert(boot))
    data.frame(analysis = analysis, param = params, estimate = drop(est), lo = ci[1, ], hi = ci[2, ],
               ratio = exp(drop(est)), ratio_lo = exp(ci[1, ]), ratio_hi = exp(ci[2, ]),
               pairs = length(unique(d$pair)), trials = length(unique(d$trial)),
               boot_failed = if (is.null(boot)) NA_integer_ else sum(!complete.cases(boot)), stringsAsFactors = FALSE)
  }
  n <- plan$n
  out <- list()
  for (m in metrics) {
    centre <- mean(plan$stages)
    d <- primary_data(tsv, m, plan$stages, centre, plan$milestones, form = "linear")
    lin <- one("linear k", d, c("gamma", "delta", "ratio at 4", sprintf("ratio at %d", n)),
               function(b) cbind(b[, 1], b[, 2], b[, 1] + b[, 2] * (first_stage - centre), b[, 1] + b[, 2] * (n - centre)))
    lin$center <- centre
    lin$dropped_T <- NA_integer_; lin$dropped_C <- NA_integer_
    all_trials <- unique(d[, c("trial", "group")])
    late <- if (n >= late_first_stage) late_first_stage:n else integer()
    d <- primary_data(tsv, m, late, if (length(late)) mean(log(late)) else NA_real_, plan$milestones)
    lt <- one(sprintf("late %d..n", late_first_stage), d, "gamma", function(b) b[, 1, drop = FALSE])
    lt$center <- if (length(late)) mean(log(late)) else NA_real_
    left <- all_trials[!all_trials$trial %in% d$trial, ]
    lt$dropped_T <- sum(left$group == 1); lt$dropped_C <- sum(left$group == 0)
    r <- rbind(lin, lt)
    r$metric <- m
    out[[length(out) + 1]] <- r
  }
  res <- do.call(rbind, out)
  rownames(res) <- NULL
  res[, c("analysis", "metric", "param", "estimate", "lo", "hi", "ratio", "ratio_lo", "ratio_hi", "center", "pairs", "trials", "boot_failed",
          "dropped_T", "dropped_C")]
}

# The note to read the functional form analyses with (2.6, DR-111, G84-5):
# a disagreement with the primary results means the conclusion depends on
# the assumed form, and the late comparison leaves out the trials that
# ended before stage 20, counted per group, so that a group truncated more
# often early is seen to lose more trials there.
form_note <- function(fs) {
  late <- fs[grepl("^late", fs$analysis), ]
  counts <- paste(sprintf("%s: T %d, C %d", late$metric, late$dropped_T, late$dropped_C), collapse = "; ")
  c("If the functional form analyses disagree with the primary results, report that the conclusion depends on the assumed functional form (formal-plan.md 2.6, DR-111).",
    sprintf("The late comparison (stages %d..n) leaves out the trials that ended before stage %d (truncated there): %s. Report these counts with it (G84-5); a group that loses more trials there is compared on its trials that went further.",
            late_first_stage, late_first_stage, counts))
}

# Whether each analysis of form_sensitivity agrees with the primary result
# (2.6, DR-111, G84). The primary conclusion is the sign of the estimate when
# Holm rejects (4.1), otherwise "0"; the sensitivity conclusion the sign of
# an interval without 0, otherwise "0". The linear model's gamma and delta
# are set against the primary gamma and delta, the late comparison's gamma
# against the primary gamma. When they differ, 2.6 reports that the
# conclusion depends on the assumed functional form.
form_agreement <- function(primary, fs) {
  conclusion <- function(lo, hi) ifelse(is.na(lo) | is.na(hi), NA_character_, ifelse(lo > 0, "+", ifelse(hi < 0, "-", "0")))
  rows <- fs[fs$param %in% c("gamma", "delta"), ]
  out <- lapply(seq_len(nrow(rows)), function(i) {
    r <- rows[i, ]
    p <- primary[primary$metric == r$metric & primary$param == r$param, ]
    pc <- if (nrow(p) != 1 || is.na(p$estimate)) NA_character_ else if (isTRUE(as.logical(p$rejected))) (if (p$estimate > 0) "+" else "-") else "0"
    sc <- conclusion(r$lo, r$hi)
    data.frame(analysis = r$analysis, metric = r$metric, param = r$param, primary = pc, sensitivity = sc,
               agrees = if (is.na(pc) || is.na(sc)) NA else pc == sc, stringsAsFactors = FALSE)
  })
  do.call(rbind, out)
}

# ---- variation ----

# The variances of the trial random intercept and slope of one group, from
# the model of 2.1 fitted to that group alone. With one trial per pair in a
# group, the pair effect cannot be told from the trial intercept and is left
# out (it goes into the intercept's variance in both groups alike; G72). AR
# and then the slope are dropped when the fit does not converge.
group_variances <- function(d) {
  d$group <- 0
  prepared <- prepare(d)
  for (flags in list(c(use_ar = 1, use_slope = 1, use_pair = 0, use_int = 1), c(use_ar = 0, use_slope = 1, use_pair = 0, use_int = 1),
                     c(use_ar = 0, use_slope = 0, use_pair = 0, use_int = 1))) {
    f <- tryCatch(fit_model(d, flags, prepared), error = function(e) NULL)
    if (!is.null(f) && isTRUE(f$converged)) {
      get <- function(name) if (name %in% names(f$par)) exp(f$par[[name]])^2 else NA_real_
      return(c(u0 = get("log_su0"), u1 = get("log_su1")))
    }
  }
  c(u0 = NA_real_, u1 = NA_real_)
}

# The stage whose l_k is nearest 0 among first_stage..n (20 for n = 43),
# l_k being centred on center.
centre_stage <- function(n = last_stage, center = mean(log(first_stage:n))) {
  k <- first_stage:n
  k[which.min(abs(log(k) - center))]
}

# The log ratios T / C of the variation measures of 2.6: the variances of
# u0 and u1 (with_model), the between-trial SD of log c(k*) at the centre
# stage, and the 90th percentile of the final cumulative cost.
variation_stats <- function(tsv, metric, n = last_stage, with_model = TRUE, plan = stage_plan(n, strict = FALSE)) {
  d <- primary_data(tsv, metric, plan$stages, plan$center, plan$milestones)
  k <- centre_stage(n, plan$center)
  tf <- trial_frame(tsv, n)
  final <- tf[[paste0("final_", metric)]]
  out <- c(
    sd_centre = log(sd(d$y[d$stage == k & d$group == 1]) / sd(d$y[d$stage == k & d$group == 0])),
    top10 = log(quantile(final[tf$group == 1], 0.9, names = FALSE) / quantile(final[tf$group == 0], 0.9, names = FALSE)))
  if (with_model) {
    vt <- group_variances(d[d$group == 1, ]); vc <- group_variances(d[d$group == 0, ])
    out <- c(var_u0 = log(vt[["u0"]] / vc[["u0"]]), var_u1 = log(vt[["u1"]] / vc[["u1"]]), out)
  }
  out
}

# Swaps the group labels of the trials of the pairs in flip, in every row.
flip_pairs <- function(tsv, flip) {
  tsv$group <- ifelse(tsv$pair %in% flip, 1 - tsv$group, tsv$group)
  tsv
}

# The variation table: per measure the ratio T / C and the permutation p
# value of its log (2.3's relabelling within pairs; the log ratio itself is
# the statistic, not studentized; G72). A statistic that cannot be computed
# counts against the hypothesis.
variation_table <- function(tsv, metric, n = last_stage, B_perm = 2000, with_model = TRUE, seed = 1, plan = stage_plan(n, strict = FALSE), B_boot = 1000) {
  set.seed(seed)
  obs <- variation_stats(tsv, metric, n, with_model, plan)
  pairs <- unique(tsv$pair)
  b <- numeric(length(obs))
  count <- function(z) { z[is.na(z)] <- Inf; as.numeric(abs(z) >= abs(obs)) }
  exact <- 2^length(pairs) <= B_perm
  if (exact) {
    for (m in 0:(2^length(pairs) - 1)) {
      flip <- pairs[bitwAnd(m, bitwShiftL(1L, seq_along(pairs) - 1L)) != 0]
      b <- b + count(variation_stats(flip_pairs(tsv, flip), metric, n, with_model, plan))
    }
    p <- b / 2^length(pairs)
  } else {
    for (i in seq_len(B_perm)) b <- b + count(variation_stats(flip_pairs(tsv, pairs[runif(length(pairs)) < 0.5]), metric, n, with_model, plan))
    p <- (b + 1) / (B_perm + 1)
  }
  # The pair bootstrap interval P11 is read by (DR-134, G168), with its own
  # seed so that the permutations stay as they were.
  set.seed(seed + 1)
  bs <- vapply(seq_len(B_boot), function(b) tryCatch(unname(variation_stats(resample_pairs(tsv), metric, n, with_model, plan)),
                                                     error = function(e) rep(NA_real_, length(obs))), numeric(length(obs)))
  bs <- matrix(bs, nrow = length(obs))
  bs[!is.finite(bs)] <- NA
  ci <- apply(bs, 1, function(x) if (all(is.na(x))) c(NA_real_, NA_real_) else quantile(x, c(0.025, 0.975), na.rm = TRUE, names = FALSE))
  data.frame(metric = metric, measure = names(obs), ratio = exp(unname(obs)), lo = exp(ci[1, ]), hi = exp(ci[2, ]),
             n_boot = rowSums(!is.na(bs)), p = p, exact = exact,
             centre_stage = centre_stage(n, plan$center), stringsAsFactors = FALSE)
}

# ---- figures ----

# Every pair's difference of each per-trial value with the median (mean for
# completion) and its interval; a lower bound is an open circle.
plot_trials <- function(tp, summary, file) {
  pdf(file, width = 7, height = 4.5)
  on.exit(dev.off())
  for (m in intersect(names(trial_kinds), unique(tp$metric))) {
    s <- tp[tp$metric == m & !is.na(tp$diff), ]
    if (nrow(s) == 0) next
    label <- switch(trial_kinds[[m]], ratio = "log(T / C)", count = "log((T + 1) / (C + 1))", diff = "T - C")
    plot(jitter(rep(1, nrow(s)), 3), s$diff, xlim = c(0.5, 1.5), xaxt = "n", xlab = "", ylab = label, main = m,
         pch = ifelse(s$bound, 1, 16), col = "#2a78d6a0")
    abline(h = 0, col = "grey")
    r <- summary[summary$metric == m, ]
    if (nrow(r) == 1 && !is.na(r$estimate)) { segments(1.2, r$lo, 1.2, r$hi, lwd = 2); points(1.2, r$estimate, pch = 18, cex = 2) }
  }
  invisible(file)
}
