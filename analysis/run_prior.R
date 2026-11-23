# The metrics added after comparing with prior TDD studies (formal-plan.md
# 2.6, DR-106 metrics 1, 2, 3 and 8; assumption G64). Writes into <out dir>:
#   prior-groups.tsv    each group's median and quartiles per metric and time point
#   prior-pairs.tsv     every pair's T, C and difference per metric and stage
#   prior-summary.tsv   median difference and pair bootstrap interval per metric and time point
#   prior.pdf           the scatter plots against cost (unless <cost.tsv> is "-")
#   codes-<scheme>.tsv  per coding directory: items per group, time point and category
#   codes-<scheme>-pairs.tsv  the T and C categories of each pair at a stage
#
# Usage: Rscript run_prior.R <runs dir> <cost.tsv | -> <out dir> <groups | pooled> [B] [coding dir]... [milestones=k,k,... | stage_plan=<file>]
# "pooled" drops the group labels (the pilot, G56): no pair differences,
# every table and figure pools both groups. B is the bootstrap replicates
# (B_boot of assumption G24). A coding directory is one of harness/cmd/style,
# read only after its coding and review are done (G51).
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "prior.R"))

args <- commandArgs(trailingOnly = TRUE)
if (length(args) < 4 || !(args[4] %in% c("groups", "pooled"))) stop("usage: run_prior.R <runs dir> <cost.tsv | -> <out dir> <groups | pooled> [B] [coding dir]...")
out <- args[3]
pooled <- args[4] == "pooled"
B <- if (length(args) >= 5) as.integer(args[5]) else 1000
codings <- if (length(args) >= 6) args[6:length(args)] else character()
# milestones=k,k,... among the trailing arguments: the milestones after a
# cut of 3.4 (stages.R, G75); the time points of every table below.
opts <- grepl("^milestones=", codings)
if (any(opts)) milestones <- as.numeric(strsplit(sub("^milestones=", "", codings[opts][1]), ",", fixed = TRUE)[[1]])
# stage_plan=<stage-plan.txt>: the milestones of that plan of 3.4 (stages.R).
planned <- grepl("^stage_plan=", codings)
if (any(planned) && any(opts)) stop("give stage_plan= or milestones=, not both")
order <- 1:43
if (any(planned)) {
  plan <- stage_plan_from_file(sub("^stage_plan=", "", codings[planned][1]))
  milestones <- plan$milestones; order <- plan$order
}
codings <- codings[!opts & !planned]
dir.create(out, showWarnings = FALSE, recursive = TRUE)
write_tsv <- function(d, name) write.table(d, file.path(out, name), sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")

d <- read_prior(args[1])
if (pooled) d <- pool(d)
write_tsv(group_summary(d), "prior-groups.tsv")
if (!pooled) {
  sd <- stage_diffs(d, prior_kinds)
  write_tsv(sd, "prior-pairs.tsv")
  write_tsv(design_summary(point_diffs(sd, milestones), B = B, kinds = prior_kinds), "prior-summary.tsv")
}
if (args[2] != "-") {
  cost <- read.delim(args[2], colClasses = c(pair = "character", trial = "character", type = "character", metric = "character"))
  plot_prior(d, cost, file.path(out, "prior.pdf"))
}
for (dir in codings) {
  # blind always writes scheme.txt; there is no default since the build scheme was withdrawn (DR-108)
  if (!file.exists(file.path(dir, "scheme.txt"))) stop("no scheme.txt in the coding directory ", dir)
  scheme <- trimws(readLines(file.path(dir, "scheme.txt"))[1])
  codes <- read_codes(dir)
  # The key keeps the stages of the records; number them as the plan runs them.
  codes$stage <- renumber_stages(codes$stage, order)
  write_tsv(code_table(codes, pooled = pooled), paste0("codes-", scheme, ".tsv"))
  if (!pooled) write_tsv(code_pairs(codes), paste0("codes-", scheme, "-pairs.tsv"))
}
