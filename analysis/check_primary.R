# Checks of primary.R: the sentences of 4.1 on fixed rows, and the whole
# chain (data, permutation test, interval, Holm) on simulated data in the
# format of harness/cmd/dataset.
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "primary.R"))
failures <- character()
check <- function(ok, what) { ok <- isTRUE(ok); cat(if (ok) "PASS" else "FAIL", what, "\n"); if (!ok) failures <<- c(failures, what) }

check(abs(practical_band("gamma") - 0.182) < 0.001 && abs(practical_band("delta", 43) - 0.077) < 0.001, "the bands of 4.1: 0.182 and 0.077 for n = 43")

row <- function(param, est, lo, hi, p, rej, e = NA, elo = NA, ehi = NA) data.frame(metric = "tok", param = param, estimate = est, lo = lo, hi = hi, p = p, rejected = rej,
  e_estimate = e, e_lo = elo, e_hi = ehi, e_stage = 86)
# DR-140: a rejection states the sign of the projected estimand only; the
# size is a reported value, and no shape is claimed.
s <- statement(row("gamma", log(1.5), log(1.2), log(1.9), 0.001, TRUE))
check(grepl("γ* > 0", s, fixed = TRUE) && grepl("高い", s) && grepl("1.50 倍（区間 [1.20, 1.90]）", s, fixed = TRUE) && grepl("近似的な検定", s) && grepl("向きだけ", s),
      "gamma rejected: the sign, with the ratio and its interval as reported values")
s <- statement(row("gamma", log(0.7), log(0.5), log(0.9), 0.001, TRUE))
check(grepl("γ* < 0", s, fixed = TRUE) && grepl("低い", s), "gamma rejected below 0: lower")
s <- statement(row("delta", 0.5, 0.2, 0.8, 0.002, TRUE, e = 1.2, elo = 0.4, ehi = 2.0), gamma = 0.3)
check(grepl("δ* > 0", s, fixed = TRUE) && grepl(sprintf("%s 倍", fmt(2^0.5)), s, fixed = TRUE) && grepl("段階 4〜43", s) && grepl("向きだけ", s) &&
      !grepl("傾向が成り立つ", s) && !grepl("A_cont", s, fixed = TRUE), "delta rejected above 0: the sign and the reported factor, no extrapolation")
s <- statement(row("delta", -0.3, -0.5, -0.1, 0.002, TRUE, e = -0.9, elo = -1.5, ehi = -0.3), gamma = -0.2)
check(grepl("δ* < 0", s, fixed = TRUE) && grepl("A_cont", s, fixed = TRUE) && grepl("段階 86", s) && grepl("検定していない", s) &&
      grepl(sprintf("%s 倍（区間 [%s, %s]）", fmt(exp(-0.9)), fmt(exp(-1.5)), fmt(exp(-0.3))), s, fixed = TRUE) && grepl("有利が広がる", s),
      "delta rejected below 0 with gamma below 0: the extrapolation under A_cont, an advantage that widens")
s <- statement(row("delta", -0.3, -0.5, -0.1, 0.002, TRUE, e = 0.1, elo = -0.5, ehi = 0.7), gamma = 0.4)
check(grepl("割高が縮む", s), "gamma above 0 and the extrapolation above 0: the extra cost shrinks")
s <- statement(row("delta", -0.3, -0.5, -0.1, 0.002, TRUE, e = -0.2, elo = -0.8, ehi = 0.4), gamma = 0.4)
check(grepl("入れ替わる", s), "gamma above 0 and the extrapolation below 0: the sides swap")
check(!any(grepl("ずつ変わる|傾向が成り立つ|冪乗に従う", c(statement(row("delta", 0.5, 0.2, 0.8, 0.002, TRUE)), statement(row("delta", -0.3, -0.5, -0.1, 0.002, TRUE, e = -0.9, elo = -1.5, ehi = -0.3), gamma = -0.2)))),
      "no claim of a shape in a rejection")
s <- statement(row("gamma", 0.05, -0.1, 0.15, 0.4, FALSE), mde = 0.3)
check(grepl("差があるとは言えない", s) && grepl("MDE は 0.300", s) && grepl("否定された", s), "gamma not rejected inside the band: the four elements and the negation")
s <- statement(row("gamma", 0.05, -0.3, 0.4, 0.4, FALSE))
check(grepl("判定できない", s) && grepl("未記入", s), "gamma not rejected across the band: undecided; MDE missing")
s <- statement(row("delta", 0.01, -0.05, 0.06, 0.6, FALSE), mde = 0.1)
check(grepl("伸び方の差は、この範囲では否定された", s), "delta not rejected inside its band")
s <- statement(row("gamma", -0.5, -0.8, -0.3, 0.02, FALSE))
check(grepl("判定できない", s) && grepl("の外にある", s), "an interval wholly outside the band of a result not rejected: undecided, outside")
s <- statement(row("gamma", NA, NA, NA, 1, FALSE))
check(grepl("推定できなかった", s), "a fit that did not converge")
check(!any(grepl("同等|傾向がある", c(statement(row("gamma", 0.05, -0.1, 0.15, 0.4, FALSE)), statement(row("delta", 0.01, -0.3, 0.3, 0.6, FALSE))))),
      "no equivalence or trend wording for a result that is not rejected")

# The whole chain on simulated data: a large effect on tok, none on time.
sim_tsv <- function(gamma, delta, metric, seed) {
  beta <- c(intercept = 0, l = 0.8, group = gamma, group_l = delta, type_b = 0.1, type_c = 0.2, milestone = 0.5)
  d <- simulate_data(10, beta, sv = 0.3, su0 = 0.4, su1 = 0.2, rho = 0.3, se = 0.5, phi = 0.4, seed = seed)
  data.frame(pair = d$pair, trial = d$trial, group = d$group, type = d$type, stage = d$stage, metric = metric, cost = exp(d$y), cens = d$cens)
}
tsv <- rbind(sim_tsv(-1.0, -0.5, "tok", 11), sim_tsv(0, 0, "time", 12))
tab <- primary_table(tsv, B_perm = 39, B_boot = 30)
check(nrow(tab) == 4 && identical(tab$param, c("gamma", "delta", "gamma", "delta")), "four hypotheses")
g <- tab[tab$metric == "tok" & tab$param == "gamma", ]
check(g$lo < g$estimate && g$estimate < g$hi && g$estimate < -0.5, "the interval holds the estimate of the large effect")
check("se_effect" %in% names(tab) && all(is.finite(tab$se_effect) & tab$se_effect > 0), "the pair bootstrap standard errors of the effects (2.6)")
check(tab$se_effect[1] < (tab$hi[1] - tab$lo[1]), "the bootstrap standard error is below the width of the 95% interval")
check(all(c("e_estimate", "e_lo", "e_hi", "e_stage") %in% names(tab)) && all(tab$e_stage == 86) &&
      all(tab$e_lo < tab$e_estimate & tab$e_estimate < tab$e_hi),
      "the extrapolation E to stage 2n with its bootstrap interval (DR-140)")
gt <- tab[tab$metric == "tok" & tab$param == "gamma", ]; dt <- tab[tab$metric == "tok" & tab$param == "delta", ]
check(abs(gt$e_estimate - (gt$estimate + dt$estimate * (log(86) - log_stage_mean))) < 1e-9 && gt$e_estimate == dt$e_estimate,
      "E is gamma + delta * l at stage 2n, on both rows of the metric")
tm <- primary_table(tsv, B_perm = 39, interval = "model")
check(all(is.finite(tm$e_lo)) && all(tm$e_lo < tm$e_estimate & tm$e_estimate < tm$e_hi), "E has a model interval when interval = model")
check(identical(tab$rejected, unname(holm(setNames(tab$p, paste(tab$metric, tab$param))))), "Holm's decisions over the four p values")
check(tab$p[tab$metric == "tok" & tab$param == "gamma"] < tab$p[tab$metric == "time" & tab$param == "gamma"], "the large effect has the smaller p value")
txt <- statements(tab, data.frame(metric = "time", param = "gamma", mde = 0.4))
check(length(txt) == 4 && grepl("MDE は 0.400", txt[3]), "a sentence per hypothesis, with the MDE where given")
cat(txt, sep = "\n")

# ---- stages cut by 3.4 (G35, G75): n, the centre of l_k and the milestones ----
p43 <- stage_plan(43); p34 <- stage_plan(34); p29 <- stage_plan(29)
check(identical(p43$milestones, c(19, 28, 32, 41, 42, 43)) && identical(p34$milestones, c(19, 28, 32, 33, 34)) && identical(p29$milestones, c(19, 28, 29)),
      "the milestones of each cut of 3.4")
check(abs(p43$center - log_stage_mean) < 1e-12 && abs(p34$center - mean(log(4:34))) < 1e-12 && identical(p29$stages, 4:29), "the centre and the stages follow n")
check(inherits(tryCatch(stage_plan(30), error = function(e) e), "error") && identical(stage_plan(30, milestones = c(19, 30))$milestones, c(19, 30)),
      "another n needs its milestones")
check(stage_plan(34, center = 2.5)$center == 2.5, "the centre can be given")
cut_tsv <- function(gamma, delta, metric, seed) {
  beta <- c(intercept = 0, l = 0.8, group = gamma, group_l = delta, type_b = 0.1, type_c = 0.2, milestone = 0.5)
  d <- simulate_data(10, beta, sv = 0.3, su0 = 0.4, su1 = 0.2, rho = 0.3, se = 0.5, phi = 0.4, stages = 1:34,
                     center = p34$center, milestones = p34$milestones, seed = seed)
  data.frame(pair = d$pair, trial = d$trial, group = d$group, type = d$type, stage = d$stage, metric = metric, cost = exp(d$y), cens = d$cens)
}
ctsv <- rbind(cut_tsv(-1.0, -0.5, "tok", 21), cut_tsv(0, 0, "time", 22))
pd34 <- primary_data(ctsv, "tok", p34$stages, p34$center, p34$milestones)
check(min(pd34$stage) == 4 && max(pd34$stage) == 34 && all(pd34$center == p34$center) && identical(pd34$milestone == 1, pd34$stage %in% c(19, 28, 32, 33, 34)),
      "primary data of a cut: stages 4..n, its centre and milestones")
ctab <- primary_table(ctsv, B_perm = 19, B_boot = 10, stages = p34$stages, center = p34$center, milestones = p34$milestones)
cg <- ctab[ctab$metric == "tok" & ctab$param == "gamma", ]
check(nrow(ctab) == 4 && cg$estimate < -0.5 && cg$lo < cg$estimate, "the chain runs on a cut")
# run_primary.R takes n, centre and milestones (run on the synthetic data)
dir <- tempfile(); dir.create(dir)
write.table(ctsv, file.path(dir, "cost.tsv"), sep = "\t", quote = FALSE, row.names = FALSE)
status <- system2("Rscript", c(file.path(model_dir, "run_primary.R"), file.path(dir, "cost.tsv"), file.path(dir, "out"), "B_perm=19", "B_boot=10", "n=34"),
                  stdout = FALSE, stderr = FALSE)
rp <- if (status == 0) read.delim(file.path(dir, "out", "primary.tsv")) else NULL
check(!is.null(rp) && isTRUE(all.equal(rp$estimate, ctab$estimate)),
      "run_primary.R with n=34 gives the same estimates")
status2 <- system2("Rscript", c(file.path(model_dir, "run_primary.R"), file.path(dir, "cost.tsv"), file.path(dir, "out2"), "B_perm=19", "B_boot=10", "n=34", "center=2.5", "milestones=19,28"),
                   stdout = FALSE, stderr = FALSE)
rp2 <- if (status2 == 0) read.delim(file.path(dir, "out2", "primary.tsv")) else NULL
check(!is.null(rp2) && !isTRUE(all.equal(rp2$estimate, rp$estimate)), "run_primary.R passes the centre and the milestones on")

# ---- the intervals and effect SEs from the model when the computation would exceed 24 hours (2.3) ----
check(identical(unique(tab$interval), "boot") && "se_effect" %in% names(tab), "by default the intervals and the effect SEs come from the pair bootstrap")
mtab <- primary_table(tsv, B_perm = 39, B_boot = 30, interval = "model")
check(identical(unique(mtab$interval), "model"), "interval = model is recorded in the table")
check(identical(mtab$p, tab$p) && identical(mtab$exact, tab$exact) && identical(mtab$estimate, tab$estimate),
      "interval = model leaves the estimates and the permutation p values as they are")
model_se <- unlist(lapply(c("tok", "time"), function(m) unname(estimate(primary_data(tsv, m))[c("se_group", "se_group_l")])))
check(isTRUE(all.equal(mtab$se_effect, model_se)), "interval = model: the effect SEs are the model's standard errors")
z <- qnorm(0.975)
check(isTRUE(all.equal(mtab$lo, mtab$estimate - z * model_se)) && isTRUE(all.equal(mtab$hi, mtab$estimate + z * model_se)),
      "interval = model: the 95% interval is the estimate plus or minus 1.96 model SEs")
check(identical(mtab$rejected, tab$rejected), "interval = model leaves Holm's decisions as they are")
check(inherits(tryCatch(primary_table(tsv, B_perm = 19, B_boot = 10, interval = "wald"), error = function(e) e), "error"), "an unknown interval is an error")
status3 <- system2("Rscript", c(file.path(model_dir, "run_primary.R"), file.path(dir, "cost.tsv"), file.path(dir, "out3"), "B_perm=19", "B_boot=10", "n=34", "interval=model"),
                   stdout = FALSE, stderr = FALSE)
rp3 <- if (status3 == 0) read.delim(file.path(dir, "out3", "primary.tsv")) else NULL
check(!is.null(rp3) && identical(unique(rp3$interval), "model") && isTRUE(all.equal(rp3$p, rp$p)) && isTRUE(all.equal(rp3$estimate, rp$estimate)) &&
        isTRUE(all.equal(rp3$hi - rp3$estimate, z * rp3$se_effect)),
      "run_primary.R interval=model writes model intervals with the same p values")

# ---- interval= from run_timing.R's decision in timing.txt (2.3, G130, G138) ----
tdir <- tempfile(); dir.create(tdir)
timing_file <- function(name, last) {
  path <- file.path(tdir, name)
  writeLines(c("pairs 20, stages 4..43", "exceeds 24 hours: yes", last), path)
  path
}
t_model <- timing_file("model.txt", "run_primary.R: interval=model")
t_boot <- timing_file("boot.txt", "run_primary.R: interval=boot")
t_none <- timing_file("none.txt", "exceeds 24 hours: no")
t_bad <- timing_file("bad.txt", "run_primary.R: interval=wald")
check(identical(timing_interval(t_model), "model") && identical(timing_interval(t_boot), "boot"), "timing.txt: the interval of its last line")
check(inherits(tryCatch(timing_interval(t_none), error = function(e) e), "error"), "timing.txt without the decision is an error")
check(inherits(tryCatch(timing_interval(t_bad), error = function(e) e), "error"), "timing.txt with an unknown interval is an error")
check(identical(choose_interval(timing = t_model), "model") && identical(choose_interval("model", t_model), "model"),
      "the interval of timing.txt, alone or with the same interval=")
check(inherits(tryCatch(choose_interval("boot", t_model), error = function(e) e), "error"), "an interval= that differs from timing.txt is an error")
check(identical(choose_interval(), "boot") && identical(choose_interval("model"), "model"), "without timing=: interval=, by default boot")
status4 <- system2("Rscript", c(file.path(model_dir, "run_primary.R"), file.path(dir, "cost.tsv"), file.path(dir, "out4"), "B_perm=19", "B_boot=10", "n=34", paste0("timing=", t_model)),
                   stdout = FALSE, stderr = FALSE)
rp4 <- if (status4 == 0) read.delim(file.path(dir, "out4", "primary.tsv")) else NULL
check(!is.null(rp4) && identical(unique(rp4$interval), "model"), "run_primary.R timing= takes the interval of timing.txt")
status5 <- suppressWarnings(system2("Rscript", c(file.path(model_dir, "run_primary.R"), file.path(dir, "cost.tsv"), file.path(dir, "out5"), "B_perm=19", "B_boot=10", "n=34",
                                                 paste0("timing=", t_model), "interval=boot"), stdout = FALSE, stderr = FALSE))
check(status5 != 0 && !file.exists(file.path(dir, "out5", "primary.tsv")), "run_primary.R stops when interval= differs from timing.txt")

# ---- a stage truncated at an observed cost of 0 (G139, G141) ----
# Trial 1-1 (T) is cut at stage 31 before any turn there: its tok row costs 0,
# its time row 5 seconds. The tok row carries nothing and has no log.
zero_cut <- function(d) {
  d <- d[!(d$trial == "1-1" & d$stage > 30), ]
  rbind(d, data.frame(pair = "1", trial = "1-1", group = 1, type = d$type[d$trial == "1-1"][1], stage = 31,
                      metric = c("tok", "time"), cost = c(0, 5), cens = 1))
}
ztsv <- zero_cut(tsv)
ztok <- primary_data(ztsv, "tok")
check(!any(ztok$trial == "1-1" & ztok$stage == 31) && all(is.finite(ztok$y)), "primary data drop a censored row of cost 0")
check(isTRUE(all.equal(estimate(ztok), estimate(primary_data(ztsv[!(ztsv$metric == "tok" & ztsv$stage == 31 & ztsv$trial == "1-1"), ], "tok")))),
      "the estimates are those without the row")
ztime <- primary_data(ztsv, "time")
check(any(ztime$trial == "1-1" & ztime$stage == 31 & ztime$cens == 1), "the time row of the same stage, above 0, stays as a lower bound")
ztab <- tryCatch(primary_table(ztsv, B_perm = 19, B_boot = 10), error = function(e) NULL)
check(!is.null(ztab) && nrow(ztab) == 4 && all(is.finite(ztab$estimate)), "the primary table runs on data with a censored row of cost 0")

if (length(failures) > 0) quit(status = 1)
cat("all checks passed\n")
