# The secondary outcomes of the main experiment (formal-plan.md 2.6;
# secondary.R, assumption G72). Writes into <out dir>:
#   secondary-trials.tsv        per-trial values: median difference (mean for
#                               completion) and pair bootstrap interval, the
#                               pairs with a lower bound, p of the stage 1 ratio
#   secondary-trial-pairs.tsv   every pair's T, C and difference of them
#   secondary-groups.tsv        each group's distribution of them
#   secondary-reached.tsv       the stage reached per group
#   secondary-stage-pairs.tsv   per stage: cost, breakdown, send-backs and
#                               cumulative values of every pair
#   secondary-stages.tsv        their median and interval at the last stage
#                               both trials reached and the milestones
#   secondary-stages.pdf, secondary-trials.pdf   the figures
#   secondary-models.tsv        the model on stages 2..n, tok_nocw, tok_nocr,
#                               truncation at the caps, the person's time
#   secondary-variation.tsv     the variation ratios and their p values
#   secondary-form.tsv          the sensitivity analyses of the functional
#                               form (DR-111): the model with k in place of
#                               l_k and the model on stages 20..n, with pair
#                               bootstrap intervals and no p values
#   form-note.txt               the note to read them with: a disagreement
#                               and, per group, the trials the late comparison
#                               leaves out for ending before stage 20 (G84-5)
#   form-agreement.tsv          with primary=: whether they agree with the
#                               primary results (DR-111)
#   design-conditions.tsv       with primary=: the conditions of 4.2 in both
#                               directions (condition 3 on the final ratio
#                               tipped against the direction; DR-110, G72)
#   design.txt                  with primary=: the sentence of 4.2
#
# Usage: Rscript run_secondary.R <cost.tsv> <out dir> [key=value ...]
#   n=43 B_perm=2000 B_boot=1000 se=model seed=1
#   center=<centre of l_k> milestones=<k,k,...>   after a cut of 3.4 (the
#                               centre and milestones of that cut unless given; G75)
#   stage_plan=<stage-plan.txt>   n and the milestones of the plan the trials ran
#   caps=<TSV of cmd/caps -caps caps.json -table>        truncation sensitivity
#   human=<h>:<TSV of cmd/caps -human-minutes h -table>,...  the person's time
#   models=1 variation=1 form=1   0 skips the model fits (they take the longest)
#   primary=<primary.tsv of run_primary.R>   the sentence of 4.2 (needs models=1)
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "secondary.R"))

args <- commandArgs(trailingOnly = TRUE)
if (length(args) < 2) stop("usage: run_secondary.R <cost.tsv> <out dir> [key=value ...]")
opt <- list(B_perm = "2000", B_boot = "1000", se = "model", seed = "1", models = "1", variation = "1", form = "1")
for (a in args[-(1:2)]) { kv <- strsplit(a, "=", fixed = TRUE)[[1]]; opt[[kv[1]]] <- paste(kv[-1], collapse = "=") }
out <- args[2]
dir.create(out, showWarnings = FALSE, recursive = TRUE)
write_tsv <- function(d, name) write.table(d, file.path(out, name), sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")
plan <- plan_from_options(opt)
n <- plan$n; B_perm <- as.integer(opt$B_perm); B_boot <- as.integer(opt$B_boot); seed <- as.integer(opt$seed)

tsv <- read.delim(args[1], colClasses = c(pair = "character", trial = "character", type = "character", metric = "character"))
tsv <- tsv[tsv$stage <= n, ]

tf <- trial_frame(tsv, n)
tp <- trial_pairs(tf)
ts <- trial_summary(tp, B = B_boot, B_perm = B_perm, seed = seed)
write_tsv(ts, "secondary-trials.tsv")
write_tsv(tp, "secondary-trial-pairs.tsv")
write_tsv(trial_groups(tf), "secondary-groups.tsv")
write_tsv(reached_table(tf), "secondary-reached.tsv")
plot_trials(tp, ts, file.path(out, "secondary-trials.pdf"))

sd <- stage_diffs(completed_stages(stage_frame(tsv)), stage_kinds)
pd <- point_diffs(sd, plan$milestones)
ss <- design_summary(pd, B = B_boot, seed = seed, kinds = stage_kinds)
write_tsv(sd, "secondary-stage-pairs.tsv")
write_tsv(ss, "secondary-stages.tsv")
plot_design(sd, pd, ss, file.path(out, "secondary-stages.pdf"), kinds = stage_kinds, points = plan$milestones)

read_caps <- function(path) read.delim(path)
if (opt$models == "1") {
  caps <- if (!is.null(opt$caps)) read_caps(opt$caps) else NULL
  human <- list()
  if (!is.null(opt$human)) for (x in strsplit(opt$human, ",", fixed = TRUE)[[1]]) {
    hp <- strsplit(x, ":", fixed = TRUE)[[1]]
    human[[hp[1]]] <- read_caps(paste(hp[-1], collapse = ":"))
  }
  models <- secondary_models(tsv, n, caps, human, B_perm = B_perm, B_boot = B_boot, se = opt$se, seed = seed, plan = plan)
  write_tsv(models, "secondary-models.tsv")
  if (!is.null(opt$primary)) {
    primary <- read.delim(opt$primary, colClasses = c(metric = "character", param = "character"))
    write_tsv(design_conditions(primary, models, tf), "design-conditions.tsv")
    writeLines(design_statement(primary, models, tf, n), file.path(out, "design.txt"))
  }
} else if (!is.null(opt$primary)) stop("primary= needs models=1 (condition 2 of 4.2 uses the model without cache reads)")
if (opt$variation == "1") {
  write_tsv(do.call(rbind, lapply(c("tok", "time"), function(m) variation_table(tsv, m, n, B_perm = B_perm, B_boot = B_boot, seed = seed, plan = plan))), "secondary-variation.tsv")
}
if (opt$form == "1") {
  fs <- form_sensitivity(tsv, plan, B_boot = B_boot, seed = seed)
  write_tsv(fs, "secondary-form.tsv")
  if (!is.null(opt$primary)) write_tsv(form_agreement(read.delim(opt$primary, colClasses = c(metric = "character", param = "character")), fs), "form-agreement.tsv")
  note <- form_note(fs)
  writeLines(note, file.path(out, "form-note.txt"))
  cat(note, sep = "\n")
}
cat("The residual defect rate is compressed by the pass criterion; its difference is understated and is not a claim about quality (formal-plan.md 2.6).\n")
