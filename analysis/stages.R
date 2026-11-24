# The stages of the analysis (formal-plan.md 1.2, 2.1, DR-084): the primary
# model's first and last stage and the milestones, shared by model.R and
# design.R, and the rows of the cost TSV that the log-cost analyses read.

# Stages of the primary model (formal-plan.md 2.1, DR-084).
first_stage <- 4
last_stage <- 43

# Milestone stages (formal-plan.md 1.2); a common fixed effect absorbs the
# jump their heavier scoring causes in both groups (DR-095).
milestones <- c(19, 28, 32, 41, 42, 43)

# The milestones of each way of cutting stages in formal-plan.md 3.4, by n
# (G35, G75). After a cut the stages are numbered in the order they run, and
# M of 1.2 (the ends of the schools, the last syntax stage, the mode stage,
# the deletion stage) is applied to that order:
#   no cut:                      1..41, mode 42, deletion 43
#   TypeScript (33..41) cut:     1..32, mode 33, deletion 34
#   and JSDuck (29..32) cut too: 1..28, mode 29 (no deletion)
cut_milestones <- list(`43` = c(19, 28, 32, 41, 42, 43), `34` = c(19, 28, 32, 33, 34), `29` = c(19, 28, 29))

# The stages of the analysis for the last stage n: the primary model's
# stages first_stage..n, the centre of l_k (the mean of log k over them
# unless given) and the milestones (those of the cut with this n unless
# given; another n needs them given, unless strict is FALSE, which keeps the
# milestones of 1.2 up to n, for checks on short synthetic data).
stage_plan <- function(n = last_stage, center = NULL, milestones = NULL, strict = TRUE) {
  stages <- first_stage:n
  if (is.null(milestones)) {
    milestones <- cut_milestones[[as.character(n)]]
    if (is.null(milestones) && strict) stop("no milestones are fixed for n = ", n, " (formal-plan.md 3.4); give them")
    if (is.null(milestones)) milestones <- cut_milestones[["43"]][cut_milestones[["43"]] <= n]
  }
  list(n = n, stages = stages, center = if (is.null(center)) mean(log(stages)) else center, milestones = milestones)
}

# The stage plan from key=value options of the run_*.R scripts: n=<last
# stage>, center=<centre of l_k>, milestones=<k,k,...>, or
# stage_plan=<stage-plan.txt> for n and the milestones of a plan of 3.4.
plan_from_options <- function(opt) {
  if (!is.null(opt$stage_plan)) {
    if (!is.null(opt$n) || !is.null(opt$milestones)) stop("give stage_plan= or n= and milestones=, not both")
    return(stage_plan_from_file(opt$stage_plan, if (is.null(opt$center)) NULL else as.numeric(opt$center)))
  }
  stage_plan(if (is.null(opt$n)) last_stage else as.integer(opt$n),
             if (is.null(opt$center)) NULL else as.numeric(opt$center),
             if (is.null(opt$milestones)) NULL else as.numeric(strsplit(opt$milestones, ",", fixed = TRUE)[[1]]))
}

# The stages each plan of formal-plan.md 3.4 runs, in order, by n: the
# numbers of 1.2 that a trial record keeps (harness stage.Plan).
plan_orders <- list(`43` = 1:43, `34` = c(1:32, 42L, 43L), `29` = c(1:28, 42L))

# Reads a plan of stages (stage-plan.txt of harness/cmd/paircount, also kept
# in every trial record): the stages in the order they run, separated by
# white space, with comments from "#". Only the plans of 3.4 are accepted.
read_stage_order <- function(path) {
  s <- scan(path, what = integer(), comment.char = "#", quiet = TRUE)
  if (!any(vapply(plan_orders, function(o) identical(as.integer(o), s), logical(1))))
    stop(path, ": not a plan of stages of formal-plan.md 3.4")
  s
}

# The order of a trial record's stages: its stage-plan.txt, or every stage
# for a record made before the plans were recorded.
record_stage_order <- function(dir) {
  path <- file.path(dir, "stage-plan.txt")
  if (file.exists(path)) read_stage_order(path) else plan_orders[["43"]]
}

# The k of the analysis of a record's stages: their positions in the order
# the plan runs them (G75); the numbers themselves with every stage.
renumber_stages <- function(stage, order) {
  k <- match(stage, order)
  if (any(is.na(k) & !is.na(stage))) stop("stages ", paste(unique(stage[is.na(k) & !is.na(stage)]), collapse = ", "), " are not in the plan")
  k
}

# The stages of the analysis for a plan's file: n is its number of stages,
# the milestones the positions of the milestones of 1.2 it keeps, and the
# centre that of stage_plan unless given.
stage_plan_from_file <- function(path, center = NULL) {
  order <- read_stage_order(path)
  p <- stage_plan(length(order), center, which(order %in% cut_milestones[["43"]]))
  p$order <- order
  p
}

# The rows of a cost TSV of harness/cmd/dataset that the analyses on log
# cost read: a stage truncated at an observed cost of 0 (no turn sent there
# after 2026-12-18 0:00, G139) is a right-censored value with a lower bound
# of 0, which adds nothing to the likelihood and has no log, so its row is
# dropped (G141). A row holds one metric, so a metric whose cost at the
# stage is above 0 keeps it as a lower bound.
informative_rows <- function(tsv) tsv[!(tsv$cens == 1 & tsv$cost == 0), , drop = FALSE]
