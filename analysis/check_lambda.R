# Checks of lambda.R (formal-plan.md 2.7, DR-101): the weighted slope on hand
# numbers, the verdicts, resampling within each model, the counting of
# dropped replicates, the whole chain on simulated data of three models with
# known group effects, and run_lambda.R on synthetic cost TSVs.
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "lambda.R"))
failures <- character()
check <- function(ok, what) { ok <- isTRUE(ok); cat(if (ok) "PASS" else "FAIL", what, "\n"); if (!ok) failures <<- c(failures, what) }

# ---- the weighted slope ----
# x = 0, 1, 2; y = 1, 3, 4; w = 1, 1, 3: weighted means 1.4 and 3.2,
# sum w dx dy = 3.08 + 0.08 + 1.44 = 4.6, sum w dx^2 = 1.96 + 0.16 + 1.08 = 3.2.
check(isTRUE(all.equal(wls_slope(c(0, 1, 2), c(1, 3, 4), c(1, 1, 3)), 4.6 / 3.2)), "wls_slope on hand numbers: 1.4375")
check(isTRUE(all.equal(wls_slope(c(0, 1, 2), c(1, 3, 4), c(1, 1, 1)), 1.5)), "equal weights give the ordinary slope 1.5")
check(isTRUE(all.equal(wls_slope(c(0, 2), c(-0.1, -0.5), c(5, 0.1)), -0.2)), "two points give their slope whatever the weights")
check(is.na(wls_slope(c(1, 1), c(0, 1), c(1, 1))), "one distinct rank gives NA")
check(isTRUE(all.equal(wls_slope(c(0, 1, 2), c(1, NA, 3), c(1, 1, 1)), 1)), "a missing gamma is left out")

# ---- the verdicts of 2.7 step 3 on hand-made intervals ----
row <- function(lambda, lo, hi) data.frame(metric = "tok", lambda = lambda, lo = lo, hi = hi, models = 3, B_used = 990L, dropped = 10L)
check(lambda_verdict(-0.5, -0.1) == "consistent" && grepl("仮説と整合する", lambda_statement(row(-0.3, -0.5, -0.1))), "upper end below 0: consistent")
check(lambda_verdict(0.1, 0.5) == "opposite" && grepl("仮説と逆向き", lambda_statement(row(0.3, 0.1, 0.5))), "lower end above 0: opposite")
check(lambda_verdict(-0.1, 0.1) == "undecided" && grepl("判断できない", lambda_statement(row(0, -0.1, 0.1))), "interval holding 0: cannot judge")
check(lambda_verdict(-0.2, 0) == "undecided" && lambda_verdict(0, 0.2) == "undecided", "an end exactly at 0 cannot judge")
s <- lambda_statement(row(-0.3, -0.5, -0.1))
check(grepl("1000 回のうち推定に失敗した 10 回を除外", s) && grepl("探索的", s) && !grepl("p =", s), "the sentence reports the dropped replicates, exploratory, no p value")
check(grepl("推定できなかった", lambda_statement(row(NA, NA, NA))), "lambda not estimated")

# ---- resampling within each model and dropped replicates, with a cheap fit ----
sim_cost <- function(gamma, n_pairs, seed, prefix = "", time_gamma = gamma, n = 29) {
  p <- stage_plan(n)
  one <- function(g, metric, s) {
    beta <- c(intercept = 0, l = 0.8, group = g, group_l = 0, type_b = 0.1, type_c = 0.2, milestone = 0.5)
    d <- simulate_data(n_pairs, beta, sv = 0.2, su0 = 0.1, su1 = 0.05, rho = 0.3, se = 0.2, phi = 0.4, stages = 1:n,
                       center = p$center, milestones = p$milestones, seed = s)
    data.frame(pair = paste0(prefix, d$pair), trial = paste0(prefix, d$trial), group = d$group, type = d$type, stage = d$stage,
               metric = metric, cost = exp(d$y), cens = d$cens, stringsAsFactors = FALSE)
  }
  rbind(one(gamma, "tok", seed), one(time_gamma, "time", seed + 1000))
}
p29 <- stage_plan(29)
spy <- sapply(c("m0-", "m1-", "m2-"), function(x) NULL)
calls <- 0
diff_fit <- function(d) {
  base <- unique(sub("#.*$", "", d$pair))
  own <- unique(substr(base, 1, 3))
  spy[[own[1]]] <<- union(spy[[own[1]]], base)
  if (length(own) > 1) return(Inf) # pairs of two models in one replicate
  if (own == "m1-") { calls <<- calls + 1; if (calls %in% c(3, 7, 10)) return(NA_real_) } # call 1 is the point estimate
  mean(d$y[d$group == 1]) - mean(d$y[d$group == 0])
}
fake <- lapply(0:2, function(q) sim_cost(-0.1 - 0.2 * q, 6, 100 + q, prefix = sprintf("m%d-", q)))
g <- model_gammas(fake, c(0, 1, 2), "tok", B_boot = 20, stages = p29$stages, center = p29$center, milestones = p29$milestones, fit = diff_fit)
check(all(vapply(0:2, function(q) all(startsWith(spy[[sprintf("m%d-", q)]], sprintf("m%d-", q))), logical(1))) && all(is.finite(g$boot) | is.na(g$boot)),
      "every replicate draws the pairs of one model only")
check(all(vapply(0:2, function(q) length(spy[[sprintf("m%d-", q)]]) == 6, logical(1))), "each model's pairs are drawn from its own six pairs")
check(identical(unname(g$table$boot_used), c(20, 17, 20)) && abs(g$table$var[2] - var(g$boot[, 2], na.rm = TRUE)) < 1e-12,
      "the variance of gamma is that of its converged bootstrap replicates")
check(!isTRUE(all.equal(g$boot[, 1] - g$table$gamma[1], g$boot[, 3] - g$table$gamma[3])), "the models' replicates are different draws")
l <- lambda_from_gammas(g)
check(l$dropped == 3 && l$B_used == 17 && l$models == 3, "a replicate with a failed fit in any model is dropped and counted (3 of 20)")
check(isTRUE(all.equal(l$lambda, wls_slope(g$table$q, g$table$gamma, 1 / g$table$var))), "the point estimate weights by 1 / bootstrap variance")
reps <- vapply(which(rowSums(is.na(g$boot)) == 0), function(b) wls_slope(c(0, 1, 2), g$boot[b, ], 1 / g$table$var), numeric(1))
check(isTRUE(all.equal(c(l$lo, l$hi), quantile(reps, c(0.025, 0.975), names = FALSE))), "the replicates use the fixed weights of the point estimate")
set.seed(1); g1 <- model_gammas(fake, c(0, 1, 2), "tok", B_boot = 5, stages = p29$stages, center = p29$center, milestones = p29$milestones, fit = diff_fit)
set.seed(99); g2 <- model_gammas(fake, c(0, 1, 2), "tok", B_boot = 5, stages = p29$stages, center = p29$center, milestones = p29$milestones, fit = diff_fit)
check(identical(g1$boot, g2$boot), "the bootstrap starts from set.seed(seed + 1) whatever the state before")
na_fit <- function(d) if (startsWith(d$pair[1], "m2-")) NA_real_ else diff_fit(d)
calls <- -100
l2 <- lambda_from_gammas(model_gammas(fake, c(0, 1, 2), "tok", B_boot = 10, stages = p29$stages, center = p29$center, milestones = p29$milestones, fit = na_fit))
check(l2$models == 2 && is.finite(l2$lambda) && l2$dropped == 0, "a model whose gamma is not estimated leaves out; two models still give lambda")
na2_fit <- function(d) if (!startsWith(d$pair[1], "m0-")) NA_real_ else diff_fit(d)
l3 <- lambda_from_gammas(model_gammas(fake, c(0, 1, 2), "tok", B_boot = 10, stages = p29$stages, center = p29$center, milestones = p29$milestones, fit = na2_fit))
check(l3$models == 1 && is.na(l3$lambda) && is.na(l3$lo) && grepl("推定できなかった", lambda_statement(l3)), "fewer than two estimated models: lambda NA")
check(inherits(tryCatch(lambda_table(fake[1], 0), error = function(e) e), "error"), "one model is refused")
# A stage truncated at a cost of 0 (G139) is left out of every model's data (G141).
zfake <- fake
zfake[[2]] <- rbind(zfake[[2]], data.frame(pair = "m1-1", trial = "m1-1-1", group = 1, type = zfake[[2]]$type[1], stage = 30, metric = "tok", cost = 0, cens = 1))
calls <- -100
zg <- model_gammas(zfake, c(0, 1, 2), "tok", B_boot = 5, stages = 4:30, center = p29$center, milestones = p29$milestones, fit = diff_fit)
check(all(is.finite(zg$table$gamma)) && all(is.finite(zg$boot)), "a censored row of cost 0 does not reach the fits")

# ---- the whole chain with the primary model of 2.1 ----
# tok: gamma = -0.1, -0.3, -0.5 by q = 0, 1, 2 (lambda = -0.2); time: flat at -0.3 (lambda = 0).
B <- 20
start <- proc.time()[["elapsed"]]
sims <- lapply(0:2, function(q) sim_cost(-0.1 - 0.2 * q, 10, 200 + q, time_gamma = -0.3))
res <- lambda_table(sims, c(0, 1, 2), B_boot = B, seed = 1, stages = p29$stages, center = p29$center, milestones = p29$milestones)
cat(sprintf("  %.0f seconds for 3 models, 2 metrics, B_boot = %d\n", proc.time()[["elapsed"]] - start, B))
print(res$gamma); print(res$lambda)
tk <- res$lambda[res$lambda$metric == "tok", ]; tm <- res$lambda[res$lambda$metric == "time", ]
gt <- res$gamma[res$gamma$metric == "tok", ]
check(nrow(res$gamma) == 6 && all(gt$lo < gt$gamma & gt$gamma < gt$hi) && all(abs(gt$gamma - c(-0.1, -0.3, -0.5)) < 0.2), "gamma per model near its truth, inside its interval")
check(abs(tk$lambda + 0.2) < 0.1, "lambda near -0.2 in the strong case")
check(tk$hi < 0 && tk$statement == "consistent", "its interval lies below 0: consistent with the hypothesis")
check(abs(tm$lambda) < 0.1 && tm$lo < 0 && tm$hi > 0 && tm$statement == "undecided", "the flat case: lambda near 0, cannot judge")
check(tk$B_used + tk$dropped == B && tm$B_used + tm$dropped == B, "replicates used and dropped add up to B_boot")
cat(vapply(seq_len(nrow(res$lambda)), function(i) lambda_statement(res$lambda[i, ]), character(1)), sep = "\n")

# ---- the exploratory version for delta (the owner's prediction; DR-134) ----
check(identical(fit_delta, fit_delta) && isTRUE(all.equal(fit_delta(primary_data(sims[[1]], "tok", stages = p29$stages, center = p29$center, milestones = p29$milestones)),
      unname(estimate(primary_data(sims[[1]], "tok", stages = p29$stages, center = p29$center, milestones = p29$milestones))[["group_l"]]))),
      "fit_delta takes the group-by-l coefficient of the primary model")

# ---- run_lambda.R on synthetic cost TSVs ----
dir <- tempfile(); dir.create(dir)
for (q in 0:2) write.table(sims[[q + 1]], file.path(dir, sprintf("cost-%d.tsv", q)), sep = "\t", quote = FALSE, row.names = FALSE)
status <- system2("Rscript", c(file.path(model_dir, "run_lambda.R"), file.path(dir, "out"),
                              sprintf("model=%d:%s", 2:0, file.path(dir, sprintf("cost-%d.tsv", 2:0))), "B_boot=3", "n=29"),
                  stdout = FALSE, stderr = FALSE)
files <- file.path(dir, "out", c("lambda-gamma.tsv", "lambda.tsv", "lambda.txt"))
check(status == 0 && all(file.exists(files)), "run_lambda.R writes lambda-gamma.tsv, lambda.tsv and lambda.txt")
if (status == 0 && all(file.exists(files))) {
  rg <- read.delim(files[1]); rl <- read.delim(files[2]); rt <- readLines(files[3])
  check(nrow(rg) == 6 && identical(rg$q, c(0L, 1L, 2L, 0L, 1L, 2L)) && isTRUE(all.equal(rg$gamma, res$gamma$gamma)),
        "run_lambda.R: the gamma per model in rank order, the same point estimates")
  check(nrow(rl) == 2 && all(c("metric", "lambda", "lo", "hi", "B_used", "dropped", "statement") %in% names(rl)) && all(rl$B_used + rl$dropped == 3),
        "run_lambda.R: lambda per metric with the replicates used and dropped")
  check(length(rt) == 2 && all(grepl("λ", rt)), "run_lambda.R: a sentence per metric")
}
st3 <- system2("Rscript", c(file.path(model_dir, "run_lambda.R"), file.path(dir, "delta"),
                           sprintf("model=%d:%s", 2:0, file.path(dir, sprintf("cost-%d.tsv", 2:0))), "B_boot=3", "n=29", "param=delta"),
               stdout = FALSE, stderr = FALSE)
dfiles <- file.path(dir, "delta", c("lambda-delta-models.tsv", "lambda-delta.tsv"))
check(st3 == 0 && all(file.exists(dfiles)) && !file.exists(file.path(dir, "delta", "lambda.txt")),
      "run_lambda.R param=delta writes the delta tables and no sentences (exploratory, DR-134)")
st2 <- system2("Rscript", c(file.path(model_dir, "run_lambda.R"), file.path(dir, "bad"), sprintf("model=0:%s", file.path(dir, "cost-0.tsv"))),
               stdout = FALSE, stderr = FALSE)
check(st2 != 0, "run_lambda.R refuses a single model")

if (length(failures) > 0) { cat(length(failures), "checks failed\n"); quit(status = 1) }
cat("all checks passed\n")
