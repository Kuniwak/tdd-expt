# The exploratory hypothesis H_ctx and its auxiliary descriptions
# (formal-plan.md 2.9, DR-112, G85). Writes into <out dir>:
#   reading-rows.tsv      the rows: trial, stage, reading, q_old, locality
#   reading-ctx.tsv       H_ctx per reading measure: slopes, interaction, pair bootstrap interval
#   reading-locality.tsv  the locality of the changes by group (descriptive)
#   reading-local.tsv     q_old ~ read * locality over both groups (descriptive)
#   reading-tests.tsv     T, C with tests and C without tests (descriptive, not causal)
#
# Usage: Rscript run_reading.R <runs dir> <out dir> <groups | pooled> [B]
# "pooled" drops the group labels (the pilot, G56). B is the bootstrap
# replicates (B_boot of G24); the seed is fixed at 1 (G75).
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "reading.R"))

args <- commandArgs(trailingOnly = TRUE)
if (length(args) < 3 || !(args[3] %in% c("groups", "pooled"))) stop("usage: run_reading.R <runs dir> <out dir> <groups | pooled> [B]")
out <- args[2]
B <- if (length(args) >= 4) as.integer(args[4]) else 1000
dir.create(out, showWarnings = FALSE, recursive = TRUE)
write_tsv <- function(d, name) write.table(d, file.path(out, name), sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")

d <- read_reading(args[1])
if (args[3] == "pooled") d <- pool(d)
write_tsv(d, "reading-rows.tsv")
write_tsv(ctx_table(d, B), "reading-ctx.tsv")
write_tsv(locality_summary(d), "reading-locality.tsv")
write_tsv(local_table(d, B), "reading-local.tsv")
write_tsv(tests_summary(d), "reading-tests.tsv")
cat("rows:", nrow(d), "pairs:", length(unique(d$pair)), "\n")
