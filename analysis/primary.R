# The primary analysis on the main experiment's data (formal-plan.md 2.1 to
# 2.4 and 4.1): for each cost metric, the estimates of gamma and delta, their
# pair bootstrap percentile intervals, the studentized permutation p values,
# Holm's procedure over the four hypotheses, and the sentences of 4.1.
#
# Input: the TSV of harness/cmd/dataset (pair, trial, group, type, stage,
# metric, cost, cens).

source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "inference.R"))

# The bands of practical significance of 4.1 (DR-083): a ratio of 1.2 on the
# stage cost for gamma, and the same ratio over the observed range of
# l_k = log k (stages 4..n) for delta (0.077 when n = 43).
practical_band <- function(param, n = last_stage) {
  if (param == "gamma") log(1.2) else log(1.2) / (log(n) - log(first_stage))
}

# The rows of one metric: estimate, interval, effect standard error and p
# value (2.3) for gamma and delta. With interval = "boot" the interval is the
# pair bootstrap percentile interval and the effect standard error the
# bootstrap's: from the bootstrap of the statistics when se = "boot",
# otherwise from B_boot replicates of its own (4.1, 2.6). With interval =
# "model", used when the computation would exceed 24 hours (2.3, run_timing.R),
# both come from the model's standard errors (estimate +- 1.96 se) and no
# bootstrap is drawn; the permutation test is the same either way.
primary_metric <- function(tsv, metric, B_perm = 2000, B_boot = 1000, se = "model", seed = 1, stages = first_stage:last_stage,
                           center = mean(log(stages)), milestones = get("milestones", envir = globalenv()), interval = c("boot", "model")) {
  interval <- match.arg(interval)
  d <- primary_data(tsv, metric, stages, center, milestones)
  pt <- permutation_test(d, B_perm = B_perm, se = se, B_boot = B_boot, seed = seed)
  est <- pt$observed$est[c("group", "group_l")]
  boot <- NULL
  if (interval == "model") {
    se_effect <- unname(pt$observed$est[c("se_group", "se_group_l")])
    ci <- rbind(est - qnorm(0.975) * se_effect, est + qnorm(0.975) * se_effect)
  } else {
    boot <- pt$observed$boot
    if (is.null(boot) && !anyNA(est)) { set.seed(seed + 1); boot <- bootstrap(d, B_boot) }
    ci <- if (is.null(boot)) matrix(NA_real_, 2, 2) else percentile_interval(boot)
    # The pair bootstrap standard errors of the effects, published for
    # replications and meta-analyses (2.6, DR-050).
    se_effect <- if (is.null(boot)) c(NA_real_, NA_real_) else apply(boot, 2, sd, na.rm = TRUE)
  }
  # The extrapolation E of DR-140: gamma + delta * l at stage 2n, the
  # difference at stage 2n were the difference to keep the line it has over
  # stages 4..n (A_cont, not tested). Reported on both rows of the metric.
  e_stage <- 2 * max(stages)
  l2n <- log(e_stage) - center
  e_est <- unname(est[1] + est[2] * l2n)
  e_ci <- if (anyNA(est)) c(NA_real_, NA_real_) else if (interval == "model") {
    o <- pt$observed$est
    s2 <- o[["se_group"]]^2 + l2n^2 * o[["se_group_l"]]^2 + 2 * l2n * o[["cov_group"]]
    e_est + c(-1, 1) * qnorm(0.975) * sqrt(s2)
  } else if (is.null(boot)) c(NA_real_, NA_real_) else unname(quantile(boot[, 1] + boot[, 2] * l2n, c(0.025, 0.975), na.rm = TRUE))
  data.frame(metric = metric, param = c("gamma", "delta"),
             estimate = unname(est), lo = unname(ci[1, ]), hi = unname(ci[2, ]),
             se_effect = unname(se_effect), interval = interval, p = unname(pt$p), exact = pt$exact, pairs = length(unique(d$pair)),
             e_estimate = e_est, e_lo = e_ci[1], e_hi = e_ci[2], e_stage = e_stage,
             stringsAsFactors = FALSE)
}

# The table of the four hypotheses with Holm's decisions (2.4).
primary_table <- function(tsv, metrics = c("tok", "time"), ...) {
  tab <- do.call(rbind, lapply(metrics, function(m) primary_metric(tsv, m, ...)))
  p <- setNames(tab$p, paste(tab$metric, tab$param))
  tab$rejected <- unname(holm(p))
  tab
}

fmt <- function(x, digits = 2) formatC(x, format = "f", digits = digits)

# The sentence of 4.1 for one row, as DR-140 revised it. mde is the MDE of
# the parameter (3.5), NA when unknown; n the last stage; gamma the estimate
# of gamma of the same metric, which words the extrapolation of a delta
# rejected below 0.
#
# A rejection states the sign proposition C_gamma or C_delta: the sign of
# the projection gamma* or delta* of the population difference onto
# (1, l_k) over stages 4..n is that of the estimate. The size is a reported
# value, not claimed, and no shape of the difference is claimed. A delta
# rejected below 0 adds the extrapolation E to stage 2n under A_cont, an
# exploratory sentence whose assumption is not tested.
statement <- function(row, mde = NA, n = last_stage, gamma = NA) {
  m <- row$metric
  label <- c(tok = "トークン", time = "時間")[[m]]
  if (is.na(row$estimate)) {
    return(sprintf("段階内コスト（%s）の%s は推定できなかった（2.1 節）。", label, if (row$param == "gamma") "γ" else "δ"))
  }
  approx <- "近似的な検定に基づく。"
  only_sign <- "主張は向きだけで、大きさは報告する値として添える。"
  if (row$param == "gamma") {
    if (isTRUE(row$rejected)) {
      up <- row$estimate > 0
      return(sprintf("C_γ（%s）：段階 4〜%d で平均すると、TDD を指示した場合の段階内コスト（%s）は、指示しない場合より%s（γ* %s 0。p = %s、Holm 法で棄却。%s）。報告する値：比の推定値 %s 倍（区間 [%s, %s]）。%s",
                     label, n, label, if (up) "高い" else "低い", if (up) ">" else "<", fmt(row$p, 4), approx,
                     fmt(exp(row$estimate)), fmt(exp(row$lo)), fmt(exp(row$hi)), only_sign))
    }
  } else if (isTRUE(row$rejected)) {
    down <- row$estimate < 0
    s <- sprintf("C_δ（%s）：段階 4〜%d で、TDD を指示した場合と指示しない場合の段階内コスト（%s）の差は、段階が進むほど%sに有利な向きへ動く（δ* %s 0。p = %s、Holm 法で棄却。%s）。報告する値：段階が 2 倍になるごとの比の変化の推定値 %s 倍（区間 [%s, %s]）。%s差の形（冪乗など）は主張しない。",
                 label, n, label, if (down) "TDD を指示した側" else "指示しない側", if (down) "<" else ">", fmt(row$p, 4), approx,
                 fmt(2^row$estimate), fmt(2^row$lo), fmt(2^row$hi), only_sign)
    if (down && !is.null(row$e_estimate) && !is.na(row$e_estimate)) {
      what <- if (is.na(gamma)) "" else if (gamma <= 0) "TDD を指示した側の有利が広がる向きの外挿である。"
              else if (row$e_estimate > 0) "TDD を指示した側の割高が縮む向きの外挿である。"
              else "段階 4〜n での割高が、段階 2n までに有利へ入れ替わる向きの外挿である。"
      s <- paste0(s, sprintf("探索的（仮定つき）：段階 %d より先でも差が段階 4〜%d と同じ直線に従うと仮定すれば（A_cont、検定していない）、段階 %d での比はおよそ %s 倍（区間 [%s, %s]）になる。%s",
                             n, n, row$e_stage, fmt(exp(row$e_estimate)), fmt(exp(row$e_lo)), fmt(exp(row$e_hi)), what))
    }
    return(s)
  }
  band <- practical_band(row$param, n)
  what <- if (row$param == "gamma") "差" else "伸び方の差"
  practical <- if (!is.na(row$lo) && row$lo > -band && row$hi < band) {
    sprintf("実務上意味のある大きさの%sは、この範囲では否定された（区間が [%s, %s] の内側にある）。", what, fmt(-band, 3), fmt(band, 3))
  } else {
    # 4.1 names the straddling interval; one wholly outside the band is
    # undecided as well, since the test did not reject (assumption G70).
    where <- if (!is.na(row$lo) && (row$lo >= band || row$hi <= -band)) "の外にある" else "をまたぐ"
    sprintf("実務上意味のある%sがあるかは判定できない（区間が [%s, %s] %s）。", what, fmt(-band, 3), fmt(band, 3), where)
  }
  sprintf("段階内コスト（%s）の %s の推定値は %s（区間 [%s, %s]、p = %s）で、差があるとは言えない。MDE は %s である。%s",
          label, if (row$param == "gamma") "γ" else "δ", fmt(row$estimate, 3), fmt(row$lo, 3), fmt(row$hi, 3), fmt(row$p, 4),
          if (is.na(mde)) "未記入" else fmt(mde, 3), practical)
}

# The sentences of every row; mdes is a data frame (metric, param, mde) or NULL.
statements <- function(tab, mdes = NULL, n = last_stage) {
  vapply(seq_len(nrow(tab)), function(i) {
    r <- tab[i, ]
    mde <- if (is.null(mdes)) NA else { x <- mdes$mde[mdes$metric == r$metric & mdes$param == r$param]; if (length(x)) x[1] else NA }
    g <- tab$estimate[tab$metric == r$metric & tab$param == "gamma"]
    statement(r, mde, n, gamma = if (length(g)) g[1] else NA)
  }, character(1))
}

# The interval= that run_timing.R decided, from the last line of its output
# timing.txt, "run_primary.R: interval=boot|model" (2.3, G130, G138).
timing_interval <- function(path) {
  lines <- grep("^run_primary\\.R: interval=", readLines(path), value = TRUE)
  if (length(lines) != 1) stop(path, ": want one line 'run_primary.R: interval=boot|model', got ", length(lines))
  v <- sub("^run_primary\\.R: interval=", "", lines)
  if (!v %in% c("boot", "model")) stop(path, ": unknown interval ", v)
  v
}

# The interval of the primary analysis: that of timing.txt when given, which
# an interval= given too must equal; otherwise interval=, by default boot
# (G138).
choose_interval <- function(given = NULL, timing = NULL) {
  if (is.null(timing)) return(if (is.null(given)) "boot" else given)
  decided <- timing_interval(timing)
  if (!is.null(given) && given != decided) stop("interval=", given, " differs from interval=", decided, " of ", timing)
  decided
}
