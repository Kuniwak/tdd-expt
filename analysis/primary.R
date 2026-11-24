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
  data.frame(metric = metric, param = c("gamma", "delta"),
             estimate = unname(est), lo = unname(ci[1, ]), hi = unname(ci[2, ]),
             se_effect = unname(se_effect), interval = interval, p = unname(pt$p), exact = pt$exact, pairs = length(unique(d$pair)),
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

# The sentence of 4.1 for one row. mde is the MDE of the parameter (3.5),
# NA when unknown; n the last stage.
statement <- function(row, mde = NA, n = last_stage) {
  m <- row$metric
  label <- c(tok = "トークン", time = "時間")[[m]]
  if (is.na(row$estimate)) {
    return(sprintf("段階内コスト（%s）の%s は推定できなかった（2.1 節）。", label, if (row$param == "gamma") "γ" else "δ"))
  }
  approx <- "近似的な検定に基づく。"
  if (row$param == "gamma") {
    if (isTRUE(row$rejected)) {
      return(sprintf("全段階を通して平均すると、TDD を指示した場合の段階内コスト（%s）は、指示しない場合の %s 倍（区間 [%s, %s]）である（p = %s、Holm 法で棄却。%s）",
                     label, fmt(exp(row$estimate)), fmt(exp(row$lo)), fmt(exp(row$hi)), fmt(row$p, 4), approx))
    }
  } else if (isTRUE(row$rejected)) {
    return(sprintf("段階数が 2 倍になるごとに、TDD を指示した場合の段階内コスト（%s）は、指示しない場合に対して %s 倍（区間 [%s, %s]）ずつ変わる（p = %s、Holm 法で棄却。%s）。観測した段階 4〜%d の範囲でこの傾向が成り立つ。",
                   label, fmt(2^row$estimate), fmt(2^row$lo), fmt(2^row$hi), fmt(row$p, 4), approx, n))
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
    statement(r, mde, n)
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
