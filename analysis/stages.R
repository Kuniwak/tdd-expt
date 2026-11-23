# The stages of the analysis (formal-plan.md 1.2, 2.1, DR-084): the primary
# model's first and last stage and the milestones, shared by model.R and
# design.R.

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
# stage>, center=<centre of l_k>, milestones=<k,k,...>.
plan_from_options <- function(opt) {
  stage_plan(if (is.null(opt$n)) last_stage else as.integer(opt$n),
             if (is.null(opt$center)) NULL else as.numeric(opt$center),
             if (is.null(opt$milestones)) NULL else as.numeric(strsplit(opt$milestones, ",", fixed = TRUE)[[1]]))
}
