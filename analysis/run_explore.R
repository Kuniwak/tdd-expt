# The exploratory aggregates registered before any result was opened
# (explore.R): the manipulation check of DR-131 and P9, P10 and P14 of
# DR-133, for one model's runs directory. Writes into <out dir>:
#   difficulty.tsv  the manipulation check, over both groups (DR-131)
#   p9.tsv          P9 for the token and the time cost
#   p10.tsv         P10 (the T group only)
#   p14.tsv         P14 (both groups)
#
# Usage: Rscript run_explore.R <runs dir> <cost.tsv> <out dir> [B]
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "compliance.R"))
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "explore.R"))

args <- commandArgs(trailingOnly = TRUE)
if (length(args) < 3) stop("usage: run_explore.R <runs dir> <cost.tsv> <out dir> [B]")
B <- if (length(args) >= 4) as.integer(args[4]) else 1000
out <- args[3]
dir.create(out, showWarnings = FALSE, recursive = TRUE)
cost <- read.delim(args[2], colClasses = c(pair = "character", trial = "character", type = "character", metric = "character"))
w <- function(d, f) write.table(d, file.path(out, f), sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")
w(difficulty(cost, read_turns(args[1])), "difficulty.tsv")
w(rbind(p9(cost, "tok", B = B), p9(cost, "time", B = B)), "p9.tsv")
trials <- read_compliance(args[1])$trials
w(p10(trials, cost, B = B), "p10.tsv")
w(p14(trials, cost, B = B), "p14.tsv")
