# The exploratory analysis of H_model (formal-plan.md 2.7, DR-101).
# Writes into <out dir>:
#   lambda-gamma.tsv   gamma of the primary model per subject model and metric,
#                      its pair bootstrap 95% interval, the bootstrap variance
#                      (the inverse of the weight) and the number of pairs
#   lambda.tsv         lambda per metric, its 95% interval, the replicates
#                      used and dropped, and the verdict
#   lambda.txt         the sentences of 2.7
#
# Usage: Rscript run_lambda.R <out dir> model=<q>:<cost.tsv> model=<q>:<cost.tsv> [...] [key=value ...]
#   q is the performance rank (Opus 5.5 = 0, Sonnet 5.5 = 1, Haiku 5.5 = 2);
#   at least two models.
#   B_boot=1000 seed=1
#   param=delta        the exploratory version on delta (DR-134): writes
#                      lambda-delta-models.tsv and lambda-delta.tsv in place of
#                      the three files above, and no sentences
#   stage_plan=<stage-plan.txt> | n=43 center=<centre of l_k> milestones=<k,k,...>
#                      the stages, as for run_primary.R (the same for every model)
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "lambda.R"))

args <- commandArgs(trailingOnly = TRUE)
if (length(args) < 3) stop("usage: run_lambda.R <out dir> model=<q>:<cost.tsv> model=<q>:<cost.tsv> [...] [key=value ...]")
out <- args[1]
opt <- list(B_boot = "1000", seed = "1", param = "gamma")
models <- character()
for (a in args[-1]) {
  kv <- strsplit(a, "=", fixed = TRUE)[[1]]
  v <- paste(kv[-1], collapse = "=")
  if (kv[1] == "model") models <- c(models, v) else opt[[kv[1]]] <- v
}
if (length(models) < 2) stop("give at least two model=<q>:<cost.tsv>")
qs <- as.numeric(sub(":.*$", "", models))
paths <- sub("^[^:]*:", "", models)
if (anyNA(qs)) stop("model=<q>:<cost.tsv> needs a numeric q")
tsvs <- lapply(paths, read.delim, colClasses = c(pair = "character", trial = "character", type = "character", metric = "character"))
plan <- plan_from_options(opt)
dir.create(out, showWarnings = FALSE, recursive = TRUE)

if (!opt$param %in% c("gamma", "delta")) stop("param must be gamma or delta")
res <- lambda_table(tsvs, qs, B_boot = as.integer(opt$B_boot), seed = as.integer(opt$seed),
                    stages = plan$stages, center = plan$center, milestones = plan$milestones,
                    fit = if (opt$param == "delta") fit_delta else fit_gamma)
if (opt$param == "delta") {
  write.table(res$gamma, file.path(out, "lambda-delta-models.tsv"), sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")
  write.table(res$lambda, file.path(out, "lambda-delta.tsv"), sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")
  quit(status = 0)
}
write.table(res$gamma, file.path(out, "lambda-gamma.tsv"), sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")
write.table(res$lambda, file.path(out, "lambda.tsv"), sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")
writeLines(vapply(seq_len(nrow(res$lambda)), function(i) lambda_statement(res$lambda[i, ]), character(1)), file.path(out, "lambda.txt"))
