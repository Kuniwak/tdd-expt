# Within-pair comparison of the design metrics (formal-plan.md 3.7, DR-036,
# DR-037): per metric the better trial wins, per family the trial winning
# more metrics wins, the stage score is (families won by T) - (families won
# by C), and the pair's summary is the score at the last stage both trials
# completed, tested by a sign test over pairs.
#
# Input: one data frame per trial with a row per completed stage and a column
# per metric, as harness/cmd/metrics writes (design.tsv), plus the F5 columns
# Coverage, Quality, Fragility when measured (NA otherwise).

# Families and the direction in which each metric is better.
families <- list(
  F1 = c(SLOC = -1, McCabeSum = -1, McCabeMean = -1, McCabeMax = -1, RegexCount = -1, RegexChars = -1, RegexOperators = -1),
  F2 = c(TouchedFiles = -1, TouchedFunctions = -1, Rework = -1, CoChange = -1, PropagationCost = -1),
  F3 = c(Duplication = -1),
  F4 = c(TypeEscapes = -1),
  F5 = c(Coverage = 1, Quality = 1, Fragility = -1)
)

# +1 when T wins the metric, -1 when C wins, 0 for a tie or when either is NA.
metric_win <- function(t, c, direction) {
  if (is.na(t) || is.na(c) || t == c) return(0)
  if ((t - c) * direction > 0) 1 else -1
}

# The score of one stage from the rows of T and C at that stage.
stage_score <- function(t_row, c_row) {
  fam <- vapply(families, function(f) {
    wins <- vapply(names(f), function(m) metric_win(t_row[[m]] %||% NA, c_row[[m]] %||% NA, f[[m]]), numeric(1))
    sign(sum(wins))
  }, numeric(1))
  sum(fam)
}

`%||%` <- function(a, b) if (is.null(a)) b else a

# The pair's summary: the score at the last stage both trials completed.
pair_score <- function(t, c) {
  common <- intersect(t$stage, c$stage)
  if (length(common) == 0) return(NA)
  k <- max(common)
  stage_score(t[t$stage == k, , drop = FALSE], c[c$stage == k, , drop = FALSE])
}

# Two-sided sign test over pairs; ties (0) are dropped.
sign_test <- function(scores) {
  s <- scores[!is.na(scores) & scores != 0]
  if (length(s) == 0) return(list(n = 0, positive = 0, p = 1))
  b <- binom.test(sum(s > 0), length(s), 0.5)
  list(n = length(s), positive = sum(s > 0), p = b$p.value)
}
