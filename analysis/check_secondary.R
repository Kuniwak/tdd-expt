# Checks of secondary.R on hand-made and simulated data in the format of
# harness/cmd/dataset.
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "secondary.R"))
failures <- character()
check <- function(ok, what) { ok <- isTRUE(ok); cat(if (ok) "PASS" else "FAIL", what, "\n"); if (!ok) failures <<- c(failures, what) }
near <- function(a, b, tol = 1e-9) isTRUE(all.equal(a, b, tolerance = tol))

# A trial's rows in the format of cmd/dataset: tok and the breakdown in
# fixed shares, time 100 times tok; cens on the truncated stage.
trial_rows <- function(pair, g, tok, sendbacks = rep(0, length(tok)), truncated = FALSE, n = 4, residual = NA, interventions = 0, usage_limits = 0) {
  k <- seq_along(tok)
  base <- data.frame(pair = as.character(pair), trial = paste0(pair, "-", g), group = as.integer(g == "T"), type = "a", stage = k,
                     cens = as.integer(truncated & k == length(k)), sendbacks = sendbacks, q = NA, q_old = NA, residual = residual,
                     reached = length(k), completed = as.integer(!truncated), interventions = interventions, usage_limits = usage_limits,
                     stringsAsFactors = FALSE)
  shares <- c(tok = 1, time = 100, tok_nocw = 0.6, tok_nocr = 0.7, tok_input = 0.1, tok_output = 0.2, tok_cache_read = 0.3, tok_cache_write = 0.4)
  do.call(rbind, lapply(names(shares), function(m) { r <- base; r$metric <- m; r$cost <- tok * shares[[m]]; r }))
}

# ---- stage and trial frames ----
tsv <- rbind(
  trial_rows(1, "T", c(2, 4, 8), sendbacks = c(1, 0, 5), truncated = TRUE, interventions = 2),
  trial_rows(1, "C", c(1, 1, 1, 1), sendbacks = c(0, 2, 0, 1), residual = 0.01, usage_limits = 1),
  trial_rows(2, "T", c(3, 3, 3, 3), residual = 0.02),
  trial_rows(2, "C", c(1, 2, 3, 4), sendbacks = c(0, 0, 3, 0), residual = 0.05))
sf <- stage_frame(tsv)
s <- sf[sf$trial == "1-T", ]
check(identical(s$cum_tok, c(2, 6, 14)) && identical(s$cum_sendbacks, c(1, 1, 6)) && near(s$tok_cache_write, c(0.8, 1.6, 3.2)), "stage frame: cumulative cost and send-backs, the breakdown")
tf <- trial_frame(tsv, n = 4)
t1 <- tf[tf$trial == "1-T", ]; c1 <- tf[tf$trial == "1-C", ]
check(t1$final_tok == 14 && t1$final_bound && t1$startup_bound && !t1$stage1_bound && t1$reached == 3 && t1$completed == 0,
      "trial frame: a trial truncated at stage 3 has lower bounds for the final and start-up sums")
check(c1$final_tok == 4 && c1$startup_tok == 3 && c1$stage1_tok == 1 && c1$completed == 1 && !c1$final_bound && c1$sendbacks_total == 3,
      "trial frame: a completed trial's sums, completion and send-backs")
check(near(c1$final_tok_nocw, 2.4) && c1$usage_limits == 1 && t1$interventions == 2 && c1$residual == 0.01, "trial frame: breakdown sums and the trial's counts")
check(trial_frame(tsv, n = 5)$completed[tf$trial == "1-C"] == 0, "completion needs stage n")
# Completion is reaching stage n (plan 2.6, "段階 43 に到達した"), so a trial
# truncated at stage n counts (the addendum to G72).
tn <- trial_frame(trial_rows(3, "T", c(1, 1, 1, 1), truncated = TRUE), n = 4)
check(tn$completed == 1 && tn$reached == 4, "completion: a trial truncated at stage n reached it")
tp <- trial_pairs(tf)
r <- tp[tp$pair == "1" & tp$metric == "final_tok", ]
check(near(r$diff, log(14 / 4)) && r$bound, "the pair's final ratio, marked as a lower bound")
r <- tp[tp$pair == "2" & tp$metric == "residual", ]
check(near(r$diff, -0.03) && !r$bound, "the residual defect rate as T - C")
r <- tp[tp$pair == "1" & tp$metric == "completed", ]
check(r$diff == -1, "completion as T - C")
summ <- trial_summary(tp, B = 50, B_perm = 100)
check(summ$stat[summ$metric == "completed"] == "mean" && near(summ$estimate[summ$metric == "completed"], -0.5), "completion: the difference of the rates (mean)")
check(summ$bound[summ$metric == "final_tok"] == 1 && summ$bound[summ$metric == "stage1_tok"] == 0, "the pairs with a lower bound are counted")
check(!is.na(summ$p[summ$metric == "stage1_tok"]) && all(is.na(summ$p[summ$metric != "stage1_tok" & summ$metric != "stage1_time"])), "only the stage 1 ratio has a p value")
g <- trial_groups(tf)
check(near(g$mean[g$group == "T" & g$metric == "completed"], 0.5) && g$n[g$group == "C" & g$metric == "residual"] == 2, "group distributions")
rt <- reached_table(tf)
check(rt$trials[rt$group == "T" & rt$reached == 3] == 1 && sum(rt$trials) == 4, "the stage reached per group")

# ---- condition 3 of 4.2: the final ratio tipped against the direction judged (DR-110, G72 (b)) ----
# pair 1: T truncated, 2 against 10; pair 2: 1 against 4; pair 3: C truncated, 3 against 2
ptsv <- rbind(trial_rows(1, "T", c(1, 1), truncated = TRUE), trial_rows(1, "C", c(5, 5), n = 2),
              trial_rows(2, "T", c(0.5, 0.5), n = 2), trial_rows(2, "C", c(2, 2), n = 2),
              trial_rows(3, "T", c(1, 2), n = 2), trial_rows(3, "C", c(1, 1), truncated = TRUE))
ptf <- trial_frame(ptsv, n = 2)
check(near(payback_ratio(ptf, "tok", "better"), 1.5), "better: a pair whose T trial was truncated counts as an infinite ratio")
check(near(payback_ratio(ptf, "tok", "worse"), 0.2), "worse: a pair whose C trial was truncated counts as a ratio of 0")
check(payback_ratio(ptf[ptf$pair == "1", ], "time", "better") == Inf && payback_ratio(ptf[ptf$pair == "3", ], "time", "worse") == 0,
      "the ratio can be infinite or 0")
pts <- trial_summary(trial_pairs(ptf), B = 20, B_perm = 20)
check(near(exp(pts$estimate[pts$metric == "final_tok"]), 0.25) && pts$bound[pts$metric == "final_tok"] == 2,
      "the final ratio of 2.6 keeps the lower bounds as they are")

# The sentence of 4.2 from the primary table, the model without cache reads
# and the tipped ratio.
prim <- function(est_tok, rej_tok, est_time, rej_time) data.frame(metric = c("tok", "tok", "time", "time"), param = c("gamma", "delta", "gamma", "delta"),
  estimate = c(0, est_tok, 0, est_time), p = 0.01, rejected = c(FALSE, rej_tok, FALSE, rej_time), stringsAsFactors = FALSE)
mods <- function(est) data.frame(analysis = "tok_nocr", metric = "tok_nocr", param = c("gamma", "delta"), estimate = c(0, est), stringsAsFactors = FALSE)
# every pair: T 1, C 4 except pair 1, whose T trial was truncated at 1 against 4
btsv <- do.call(rbind, lapply(1:5, function(p) rbind(trial_rows(p, "T", c(0.5, 0.5), truncated = p == 1, n = 2), trial_rows(p, "C", c(2, 2), n = 2))))
btf <- trial_frame(btsv, n = 2)
# DR-140: the claim needs D+ (condition 1) only; conditions 2 and 3 are
# exploratory values always attached to it.
s <- design_statement(prim(-0.1, TRUE, -0.05, FALSE), mods(-0.02), btf, n = 2)
check(grepl("より良い設計になる", s[1]) && grepl("2 段階にわたって", s[3]) && grepl("TDD を指示した側に有利な向き", s[3]) && !grepl("回収", s[3]) &&
      length(s) == 4 && grepl("探索的", s[4]) && grepl("-0.020", s[4], fixed = TRUE) && grepl("0.25", s[4], fixed = TRUE),
      "better: the sentences of D+ with the exploratory values of conditions 2 and 3")
c3 <- design_conditions(prim(-0.1, TRUE, -0.05, FALSE), mods(-0.02), btf)
check(near(c3$value[c3$direction == "better" & c3$condition == "3 tok"], 0.25) && all(c3$met[c3$direction == "better"]) &&
      identical(unique(c3$role[c3$condition == "1"]), "claim") && all(c3$role[c3$condition != "1"] == "exploratory"),
      "better: the conditions, the tipped ratio of the rejected metric, and which row is the claim")
# five pairs with T truncated in three: the tipped median is infinite
ttsv <- do.call(rbind, lapply(1:5, function(p) rbind(trial_rows(p, "T", c(0.5, 0.5), truncated = p <= 3, n = 2), trial_rows(p, "C", c(2, 2), n = 2))))
s <- design_statement(prim(-0.1, TRUE, -0.05, FALSE), mods(-0.02), trial_frame(ttsv, n = 2), n = 2)
check(grepl("より良い設計になる", s[1]) && grepl("Inf", s[4]), "better: written though the ratio does not fall below 1, which is reported")
check(grepl("書かない", design_statement(prim(-0.1, TRUE, 0.05, FALSE), mods(-0.02), btf, n = 2)), "better: a positive delta not rejected fails D+")
check(grepl("より良い設計になる", design_statement(prim(-0.1, TRUE, -0.05, FALSE), mods(0.01), btf, n = 2)[1]),
      "better: the model without cache reads is reported, not a condition")
check(grepl("書かない", design_statement(prim(-0.1, FALSE, -0.05, FALSE), mods(-0.02), btf, n = 2)), "nothing rejected: not written")
check(grepl("書かない", design_statement(prim(NA, TRUE, -0.05, FALSE), mods(-0.02), btf, n = 2)), "an estimate that could not be made: not written")
# worse: T costs more; C truncated in pair 1
wtsv <- do.call(rbind, lapply(1:5, function(p) rbind(trial_rows(p, "T", c(2, 2), n = 2), trial_rows(p, "C", c(0.5, 0.5), truncated = p == 1, n = 2))))
s <- design_statement(prim(0.1, FALSE, 0.2, TRUE), mods(0.03), trial_frame(wtsv, n = 2), n = 2)
check(grepl("より悪い設計になる", s[1]) && grepl("指示しない側に有利な向き", s[3]) && grepl("4.00", s[4], fixed = TRUE), "worse: the reversed sentences of D-")
w3 <- design_conditions(prim(0.1, FALSE, 0.2, TRUE), mods(0.03), trial_frame(wtsv, n = 2))
check(identical(w3$condition[w3$direction == "worse"], c("1", "2", "3 time")) && near(w3$value[w3$direction == "worse" & w3$condition == "3 time"], 4),
      "worse: condition 3 only for the rejected metric")
ctsv <- do.call(rbind, lapply(1:5, function(p) rbind(trial_rows(p, "T", c(2, 2), n = 2), trial_rows(p, "C", c(0.5, 0.5), truncated = p <= 3, n = 2))))
check(grepl("より悪い設計になる", design_statement(prim(0.1, FALSE, 0.2, TRUE), mods(0.03), trial_frame(ctsv, n = 2), n = 2)[1]),
      "worse: written though the C truncations keep the ratio from rising above 1")

# ---- the permutation test of the stage 1 ratio ----
check(near(sign_flip_test(c(1, 2, 3)), 2 / 8), "exact sign flips: 3 positive differences give p = 2 / 8")
check(near(sign_flip_test(c(1, -1, 2, -2)), 1), "symmetric differences give p = 1")
p <- sign_flip_test(rnorm(15, 2, 1), B_perm = 200)
check(p > 0 && p < 0.02, "a large effect over 15 pairs has a small p from random flips")
check(is.na(sign_flip_test(c(1))) && sign_flip_test(c(0, 0, 0)) == 1, "too few pairs give NA; no difference gives 1")

# ---- truncation sensitivity and the person's time ----
caps <- data.frame(stage = 1:4, tok = c(10, 20, 30, 40), time = c(100, 200, 300, 400))
fl <- fill_truncated(tsv, caps, n = 4)
s <- fl[fl$trial == "1-T" & fl$metric == "tok", ]
s <- s[order(s$stage), ]
check(identical(s$stage, 1:4) && s$cost[4] == 40 && s$cost[3] == 8 && all(s$cens == 0), "truncated trial: the stages after it at the cap, all uncensored")
check(nrow(fl[fl$metric == "tok_input", ]) == nrow(tsv[tsv$metric == "tok_input", ]) && nrow(fl[fl$trial == "2-C" & fl$metric == "time", ]) == 4,
      "other metrics and completed trials stay")
hcaps <- data.frame(stage = 1:4, tok = 1e9, time = c(1000, 1000, 1000, 1000))
hd <- human_data(tsv, 5, hcaps, n = 4)
s <- hd[hd$trial == "2-C", ]
# 2-C: time 100 200 300 400 + 300 * (0 0 3 0) = 100 200 1200 -> truncated at stage 3 at the cap
check(identical(s$stage, 1:3) && s$cost[3] == 1000 && s$cens[3] == 1 && s$metric[1] == "h5", "c^h reaching its cap truncates the trial there")
s <- hd[hd$trial == "1-T", ]
# 1-T: 200 + 300, 400, 800 + 1500 = 2300 -> c^h reaches the cap only at its real truncation, which stays with c^h as the bound
check(nrow(s) == 3 && s$cens[3] == 1 && s$cost[3] == 2300, "a real truncation stays where it was, with c^h as its lower bound")
check(attr(hd, "post_hoc_truncations") == 1 && attr(hd, "kept_truncations") == 1, "the truncations are counted")
hd <- human_data(tsv, 5, data.frame(stage = 1:4, tok = 1e9, time = c(400, 1e9, 1e9, 1e9)), n = 4)
s <- hd[hd$trial == "1-T", ]
check(nrow(s) == 1 && s$cens == 1 && s$cost == 400 && attr(hd, "kept_truncations") == 0, "a cap reached before the real truncation truncates there, at the cap")
hd <- human_data(tsv, 0, data.frame(stage = 1:4, tok = 1e9, time = 1e9), n = 4)
check(attr(hd, "kept_truncations") == 1 && attr(hd, "post_hoc_truncations") == 0 && near(hd$cost[hd$trial == "2-C"], c(100, 200, 300, 400)),
      "h = 0 under high caps keeps the experiment's truncation and the time")

# ---- simulated data: variation and the models ----
sim_tsv <- function(n_pairs, gamma, su0_t, seed) {
  beta <- c(intercept = 0, l = 0.8, group = gamma, group_l = 0, type_b = 0, type_c = 0, milestone = 0.3)
  d <- simulate_data(n_pairs, beta, sv = 0.2, su0 = 0.3, su1 = 0.1, rho = 0, se = 0.3, phi = 0.3, stages = 1:12, seed = seed)
  set.seed(seed)
  # widen the T trials' intercepts
  for (tr in unique(d$trial[d$group == 1])) d$y[d$trial == tr] <- d$y[d$trial == tr] + rnorm(1, 0, su0_t)
  rows <- lapply(split(d, d$trial), function(s) {
    g <- if (s$group[1] == 1) "T" else "C"
    r <- trial_rows(s$pair[1], g, exp(s$y), sendbacks = rpois(nrow(s), 2), n = 12)
    r$type <- s$type[1]
    r
  })
  do.call(rbind, rows)
}
sim <- sim_tsv(8, -0.8, 1.2, 3)
v <- variation_table(sim, "tok", n = 12, B_perm = 39, with_model = FALSE)
check(identical(v$measure, c("sd_centre", "top10")) && !v$exact[1] && all(v$p > 0 & v$p <= 1) && v$centre_stage[1] == centre_stage(12),
      "variation without the model: two ratios with permutation p values")
check(v$ratio[v$measure == "sd_centre"] > 1, "the wider T trials have the larger SD at the centre stage")
vb <- variation_table(sim, "tok", n = 12, B_perm = 39, B_boot = 60, with_model = FALSE)
check(all(vb$lo <= vb$ratio + 1e-9 & vb$ratio - 1e-9 <= vb$hi) && all(vb$n_boot > 0) && identical(vb$p, v$p),
      "variation: a pair bootstrap interval of each ratio, and the same p values (G168)")
check(centre_stage(43) == 20, "the stage nearest l_k = 0 is 20 for n = 43")
check(centre_stage(34) == centre_stage(34, stage_plan(34)$center) && centre_stage(34, 2.5) == 12, "the centre stage follows the centre of l_k (G75)")
vs <- variation_stats(sim, "tok", n = 12, with_model = TRUE)
check(all(c("var_u0", "var_u1") %in% names(vs)) && vs[["var_u0"]] > 0, "the T trials' intercept variance is the larger")

t0 <- proc.time()[["elapsed"]]
models <- secondary_models(sim, n = 12, caps = data.frame(stage = 1:12, tok = 1e3, time = 1e5),
                           human = list("5" = data.frame(stage = 1:12, tok = 1e9, time = 1e9)), B_perm = 9, B_boot = 9)
cat(sprintf("models: %.0f seconds\n", proc.time()[["elapsed"]] - t0))
check(identical(unique(models$analysis), c("stages 2..n", "tok_nocw", "tok_nocr", "truncation at the caps", "person's time h = 5")),
      "every model-based analysis is there")
g <- models[models$analysis == "stages 2..n" & models$metric == "tok" & models$param == "gamma", ]
check(g$estimate < -0.3 && g$lo < g$estimate && g$estimate < g$hi && g$se_effect > 0, "stages 2..n recover the large effect with an interval and a bootstrap SE")
check(near(models$estimate[models$analysis == "tok_nocw" & models$param == "gamma"], models$estimate[models$analysis == "stages 2..n" & models$param == "gamma" & models$metric == "tok"], 1),
      "the cost without cache writes is a fixed share here, so its gamma is near that of tok")
check(grepl("added 0", models$note[models$analysis == "person's time h = 5"][1]), "the person's time notes its truncations")

# run_secondary.R writes the conditions and the sentence of 4.2 from primary.tsv
dir <- tempfile(); dir.create(dir)
write.table(sim, file.path(dir, "cost.tsv"), sep = "\t", quote = FALSE, row.names = FALSE)
write.table(prim(-0.1, TRUE, -0.05, FALSE), file.path(dir, "primary.tsv"), sep = "\t", quote = FALSE, row.names = FALSE)
status <- system2("Rscript", c(file.path(model_dir, "run_secondary.R"), file.path(dir, "cost.tsv"), file.path(dir, "out"), "n=12", "milestones=12", "B_perm=9", "B_boot=9",
                               "variation=0", paste0("primary=", file.path(dir, "primary.tsv"))), stdout = FALSE, stderr = FALSE)
rc <- if (status == 0) read.delim(file.path(dir, "out", "design-conditions.tsv"), colClasses = c(condition = "character")) else NULL
check(!is.null(rc) && identical(rc$condition, c("1", "2", "3 tok", "1", "2", "3 tok")) && file.exists(file.path(dir, "out", "design.txt")) &&
        near(rc$value[rc$direction == "better" & rc$condition == "3 tok"], payback_ratio(trial_frame(sim, 12), "tok", "better")),
      "run_secondary.R with primary= writes the conditions and the sentence of 4.2")
status <- system2("Rscript", c(file.path(model_dir, "run_secondary.R"), file.path(dir, "cost.tsv"), file.path(dir, "out2"), "n=12", "milestones=12", "models=0", "variation=0",
                               paste0("primary=", file.path(dir, "primary.tsv"))), stdout = FALSE, stderr = FALSE)
check(status != 0, "primary= without the models stops")

# ---- the functional form (DR-111, G84) ----
as_tsv <- function(d, metric = "tok") data.frame(pair = as.character(d$pair), trial = d$trial, group = d$group, type = d$type, stage = d$stage,
                                                 metric = metric, cost = exp(d$y), cens = d$cens, stringsAsFactors = FALSE)
p43 <- stage_plan(43)
check(near(mean(stage_plan(43)$stages), 23.5) && near(mean(stage_plan(34)$stages), 19) && near(mean(stage_plan(29)$stages), 16.5),
      "the centre of k is the mean of k over 4..n: 23.5, 19, 16.5 for the cuts of 3.4")
# 1. The true form is linear in k: the T/C ratio falls by exp(-0.03) per
# stage, from exp(0.585) = 1.79 at stage 4 to exp(-0.585) = 0.56 at stage 43.
lin_beta <- c(intercept = 0, l = 0.03, group = 0, group_l = -0.03, type_b = 0.1, type_c = 0.2, milestone = 0.5)
lin <- simulate_data(10, lin_beta, sv = 0.3, su0 = 0.4, su1 = 0.005, rho = 0.3, se = 0.5, phi = 0.4, stages = 1:43, center = 23.5,
                     milestones = p43$milestones, seed = 41, form = "linear")
t0 <- proc.time()[["elapsed"]]
fs <- form_sensitivity(as_tsv(lin), p43, metrics = "tok", B_boot = 30)
cat(sprintf("functional form, 10 pairs, B_boot = 30: %.0f seconds\n", proc.time()[["elapsed"]] - t0))
print(fs)
fl <- fs[fs$analysis == "linear k", ]
check(identical(fl$param, c("gamma", "delta", "ratio at 4", "ratio at 43")) && all(fl$center == 23.5), "the linear model's rows and its centre")
dl <- fl[fl$param == "delta", ]
check(dl$hi < 0 && abs(dl$estimate + 0.03) < 0.012 && dl$lo < -0.03 && -0.03 < dl$hi, "a true slope difference linear in k: the model with k finds delta < 0 and its interval holds -0.03")
r4 <- fl[fl$param == "ratio at 4", ]; rn <- fl[fl$param == "ratio at 43", ]
check(near(r4$estimate, fl$estimate[1] + dl$estimate * (4 - 23.5)) && near(rn$estimate, fl$estimate[1] + dl$estimate * (43 - 23.5)) &&
        near(rn$ratio, exp(rn$estimate)) && r4$ratio_lo > 1 && rn$ratio_hi < 1,
      "the ratios T / C at stages 4 and n: exp(gamma + delta (k - centre)), above 1 at 4 and below 1 at 43")
# 2. A difference only after stage 20: T costs exp(-0.8) of C from stage 20
# on, the same before.
late_beta <- c(intercept = 0, l = 0.8, group = 0, group_l = 0, type_b = 0.1, type_c = 0.2, milestone = 0.5)
lt <- simulate_data(10, late_beta, sv = 0.3, su0 = 0.4, su1 = 0.2, rho = 0.3, se = 0.5, phi = 0.4, stages = 1:43, center = p43$center,
                    milestones = p43$milestones, seed = 42)
lt$y <- lt$y - 0.8 * (lt$group == 1 & lt$stage >= 20)
fs2 <- form_sensitivity(as_tsv(lt), p43, metrics = "tok", B_boot = 30)
glate <- fs2[fs2$analysis == "late 20..n", ]
check(nrow(glate) == 1 && near(glate$center, mean(log(20:43))) && glate$hi < 0 && abs(glate$estimate + 0.8) < 0.3 && glate$lo < -0.8 && -0.8 < glate$hi,
      "a difference only in the late stages: the model on stages 20..n finds it, its interval holds -0.8")
g_all <- estimate(primary_data(as_tsv(lt), "tok", p43$stages, p43$center, p43$milestones))[["group"]]
cat(sprintf("  gamma on 4..43: %.3f; on 20..43: %.3f\n", g_all, glate$estimate))
check(abs(glate$estimate) > abs(g_all), "the late difference is diluted in the primary gamma over 4..43 and not in the late comparison")
# The late comparison after a cut, and with no late stage at all.
fs3 <- form_sensitivity(as_tsv(lt[lt$stage <= 34, ]), stage_plan(34), metrics = "tok", B_boot = 5)
check(near(fs3$center[fs3$analysis == "late 20..n"], mean(log(20:34))) && identical(fs3$param[fs3$analysis == "linear k"][4], "ratio at 34") &&
        near(fs3$center[1], 19), "after a cut: stages 20..34, the centre of k 19 and the ratio at 34")
# The trials truncated before stage 20 leave the late comparison; their
# number per group goes with it (G84-5, the third audit).
cut_before <- function(d, trial, last) {
  keep <- d$trial != trial | d$stage <= last
  d <- d[keep, ]
  d$cens[d$trial == trial & d$stage == last] <- 1L
  d
}
lt_cut <- cut_before(cut_before(cut_before(lt, "3-1", 15), "6-1", 19), "5-0", 10)
fs5 <- form_sensitivity(as_tsv(lt_cut), p43, metrics = "tok", B_boot = 3)
l5 <- fs5[fs5$analysis == "late 20..n", ]
check(l5$dropped_T == 2 && l5$dropped_C == 1 && l5$trials == 17 && all(is.na(fs5$dropped_T[fs5$analysis == "linear k"])),
      "the late comparison counts per group the trials it leaves out for ending before stage 20")
note <- form_note(fs5)
check(any(grepl("tok: T 2, C 1", note, fixed = TRUE)) && any(grepl("before stage 20", note, fixed = TRUE)) && any(grepl("functional form", note, fixed = TRUE)),
      "the note of the functional form names the trials left out of the late comparison per group")
fs4 <- form_sensitivity(sim, stage_plan(12, milestones = 12), metrics = "tok", B_boot = 5)
check(is.na(fs4$estimate[fs4$analysis == "late 20..n"]) && fs4$pairs[fs4$analysis == "late 20..n"] == 0 && !is.na(fs4$estimate[1]),
      "with n < 20 the late comparison is empty and the linear model still runs")
check(file.exists(file.path(dir, "out", "secondary-form.tsv")) && file.exists(file.path(dir, "out", "form-agreement.tsv")) &&
        any(grepl("before stage 20", readLines(file.path(dir, "out", "form-note.txt")), fixed = TRUE)),
      "run_secondary.R writes secondary-form.tsv, form-note.txt and, with primary=, form-agreement.tsv")
pa <- data.frame(metric = "tok", param = c("gamma", "delta"), estimate = c(-0.3, 0.01), rejected = c(TRUE, FALSE))
fa <- data.frame(analysis = c("linear k", "linear k", "linear k", "late 20..n"), metric = "tok", param = c("gamma", "delta", "ratio at 4", "gamma"),
                 lo = c(-0.5, 0.001, 0.1, -0.2), hi = c(-0.1, 0.004, 0.4, 0.1))
ag <- form_agreement(pa, fa)
check(identical(ag$param, c("gamma", "delta", "gamma")) && identical(ag$primary, c("-", "0", "-")) && identical(ag$sensitivity, c("-", "+", "0")) &&
        identical(ag$agrees, c(TRUE, FALSE, FALSE)), "agreement: the primary decision against the sign of the interval; the late gamma against the primary gamma")

# ---- completed stages only (G72, G166) ----
cs <- completed_stages(stage_frame(tsv))
check(!any(cs$trial == "1-T" & cs$stage == 3) && any(cs$trial == "1-T" & cs$stage == 2), "a truncated stage is left out of the per-stage tables")
cd <- stage_diffs(cs, stage_kinds)
check(max(cd$stage[cd$pair == "1"]) == 2, "the last stage of a pair is the last one both trials completed")
# ---- figures ----
pf <- tempfile(fileext = ".pdf")
sd2 <- stage_diffs(stage_frame(sim), stage_kinds)
pd2 <- point_diffs(sd2, integer())
plot_design(sd2, pd2, design_summary(pd2, B = 20, kinds = stage_kinds), pf, kinds = stage_kinds)
check(file.exists(pf), "the per-stage figures")
tf2 <- trial_frame(sim, 12); tp2 <- trial_pairs(tf2)
plot_trials(tp2, trial_summary(tp2, B = 20, B_perm = 50), pf)
check(file.exists(pf), "the per-trial figures")

# ---- a stage truncated at an observed cost of 0 (G139, G141, G142) ----
# The first T trial of sim is cut at stage 11 before any turn there: every
# metric costs 0 at it, except the time, 5 seconds.
zt <- sort(unique(sim$trial[sim$group == 1]))[1]
zsim <- sim[!(sim$trial == zt & sim$stage == 12), ]
zsim$cens[zsim$trial == zt & zsim$stage == 11] <- 1L
zsim$cost[zsim$trial == zt & zsim$stage == 11] <- ifelse(zsim$metric[zsim$trial == zt & zsim$stage == 11] == "time", 5, 0)
zcaps <- data.frame(stage = 1:12, tok = 1e3, time = 1e5)
zf <- fill_truncated(zsim, zcaps, n = 12)
zs <- zf[zf$trial == zt & zf$metric == "tok", ]; zs <- zs[order(zs$stage), ]
check(identical(as.integer(zs$stage), 1:12) && all(zs$cost[11:12] == 1e3) && all(zs$cens == 0), "fill_truncated: a stage truncated at 0 gets its cap, as the stages after it")
zw <- zf[zf$trial == zt & zf$metric == "time", ]; zw <- zw[order(zw$stage), ]
check(zw$cost[11] == 5 && zw$cost[12] == 1e5 && all(zw$cens == 0), "fill_truncated: a stage above 0 keeps its lower bound")
zm <- tryCatch(secondary_models(zsim, n = 12, caps = zcaps, human = list("5" = data.frame(stage = 1:12, tok = 1e9, time = 1e9)), B_perm = 9, B_boot = 9),
               error = function(e) NULL)
check(!is.null(zm) && all(is.finite(zm$estimate[zm$param == "gamma"])), "the model-based secondary outcomes run on data with a stage truncated at 0")
zfs <- tryCatch(form_sensitivity(zsim, stage_plan(12, milestones = 12), metrics = "tok", B_boot = 5), error = function(e) NULL)
check(!is.null(zfs) && is.finite(zfs$estimate[zfs$analysis == "linear k" & zfs$param == "gamma"]), "the functional form runs on data with a stage truncated at 0")
# The rows cmd/dataset writes for a T trial cut at stage 2 before its turn
# there (G139, G145): stage 2 censored at cost 0 in every metric. The trial
# is truncated, its final sum a lower bound, and condition 3 tips the pair
# against "better" (G72 (b)); the sensitivity analysis gives stage 2 its cap
# (G142).
etsv <- rbind(trial_rows(1, "T", c(1, 0), truncated = TRUE, n = 2), trial_rows(1, "C", c(5, 5), n = 2),
              trial_rows(2, "T", c(1, 1), n = 2), trial_rows(2, "C", c(2, 2), n = 2))
etf <- trial_frame(etsv, n = 2)
et <- etf[etf$trial == "1-T", ]
check(et$truncated && et$final_bound && et$final_tok == 1 && et$completed == 1, "trial frame: a trial cut at stage 2 before its turn is truncated there")
check(payback_ratio(etf, "tok", "better") == Inf && near(payback_ratio(etf, "tok", "worse"), sqrt(0.1 * 0.5)),
      "condition 3: a T trial cut before its turn counts as an infinite ratio for better")
ef <- fill_truncated(etsv, data.frame(stage = 1:2, tok = 1e3, time = 1e5), n = 2)
check(all(ef$cost[ef$trial == "1-T" & ef$stage == 2 & ef$metric == "tok"] == 1e3) && all(ef$cost[ef$trial == "1-T" & ef$stage == 2 & ef$metric == "time"] == 1e5) &&
      all(ef$cens[ef$metric %in% c("tok", "time")] == 0), "fill_truncated: the stage cut before its turn gets its cap in tok and time")

if (length(failures) > 0) quit(status = 1)
cat("all checks passed\n")
