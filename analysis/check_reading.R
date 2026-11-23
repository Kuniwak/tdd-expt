# Checks of reading.R (H_ctx of formal-plan.md 2.9, DR-112, G85) on
# hand-made records and simulated data.
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "reading.R"))
failures <- character()
check <- function(ok, what) { ok <- isTRUE(ok); cat(if (ok) "PASS" else "FAIL", what, "\n"); if (!ok) failures <<- c(failures, what) }
near <- function(a, b, tol = 1e-9) isTRUE(all.equal(a, b, tolerance = tol))
write_tsv_file <- function(d, path) write.table(d, path, sep = "\t", quote = FALSE, row.names = FALSE, na = "NA")

# ---- reading one trial record ----
rec <- tempfile(); dir.create(rec)
write_tsv_file(data.frame(stage = c(1, 2, 3, 4), body_lines = c(0, 10, 20, 30), read_lines = c(0, 7, 5, 30), read_first = c(NA, 0.7, 0.25, 1),
                          read_mean = c(1, 0.5, 0.25, 1), read_edits = 1, body_edits = 2, compactions = c(0, 0, 1, 0), greps = 0), file.path(rec, "reading.tsv"))
write_tsv_file(data.frame(stage = c(2, 3), q = 0.1, q_new = 0, q_old = c(0.02, 0.05), q_invalid = 0), file.path(rec, "stage-end.tsv"))
write_tsv_file(data.frame(stage = c(2, 3), SLOC = 10, TouchedFunctionShare = c(0.5, 0.2), TouchedFiles = c(1, 2), TestFiles = c(0, 1)), file.path(rec, "design.tsv"))
r <- read_reading_trial(rec)
check(identical(r$stage, 2:3), "the stage ends with both a reading and a stage-end rate")
check(near(r$read_first, c(0.7, 0.25)) && near(r$q_old, c(0.02, 0.05)) && r$compactions[2] == 1, "reading and q_old joined by stage")
check(near(r$TouchedFunctionShare, c(0.5, 0.2)) && identical(r$TestFiles, c(0L, 1L)), "locality and test files from design.tsv")
unlink(file.path(rec, "design.tsv"))
r <- read_reading_trial(rec)
check(nrow(r) == 2 && all(is.na(r$TouchedFiles)), "without design.tsv the locality is NA")
check(nrow(read_reading_trial(tempfile())) == 0, "a record without reading.tsv has no rows")
# a record of a cut plan is renumbered (G75)
cut <- tempfile(); dir.create(cut)
writeLines(c("# TypeScript cut", paste(c(1:32, 42, 43), collapse = " ")), file.path(cut, "stage-plan.txt"))
write_tsv_file(data.frame(stage = c(32, 42), body_lines = 1, read_lines = 1, read_first = 1, read_mean = 1, read_edits = 1, body_edits = 1, compactions = 0, greps = 0), file.path(cut, "reading.tsv"))
write_tsv_file(data.frame(stage = c(32, 42), q = 0, q_new = 0, q_old = 0, q_invalid = 0), file.path(cut, "stage-end.tsv"))
check(identical(read_reading_trial(cut)$stage, c(32L, 33L)), "stages in the order of the record's plan")

# ---- a runs directory in both layouts ----
runs <- tempfile(); dir.create(runs)
writeLines(c("1 main attempt1", "2 main attempt1"), file.path(runs, "done.txt"))
for (g in c("T", "C")) { d <- file.path(runs, "pair1", "attempt1", g); dir.create(d, recursive = TRUE); file.copy(file.path(rec, c("reading.tsv", "stage-end.tsv")), d) }
a2 <- file.path(runs, "pair2", "attempt1"); dir.create(a2, recursive = TRUE)
writeLines(c("0123456789ab\tC", "ba9876543210\tT"), file.path(a2, "groups.tsv"))
for (n in c("0123456789ab", "ba9876543210")) { dir.create(file.path(a2, n)); file.copy(file.path(rec, c("reading.tsv", "stage-end.tsv")), file.path(a2, n)) }
rr <- read_reading(runs)
check(nrow(rr) == 8 && setequal(rr$trial, c("1-T", "1-C", "2-T", "2-C")) && all(rr$group[rr$trial == "2-T"] == 1), "both layouts, groups from groups.tsv")

# ---- simulated pairs ----
# q_old = 0.02 + slope_g * (1 - read) + 0.002 log k + noise: slope_C and
# slope_T are the rises of q_old from reading everything to nothing.
simulate <- function(pairs, rise_C, rise_T, stages = 2:30, seed = 3, sd = 0.01) {
  set.seed(seed)
  rows <- list()
  for (p in seq_len(pairs)) for (g in c("T", "C")) {
    read <- runif(length(stages))
    loc <- runif(length(stages))
    rise <- if (g == "T") rise_T else rise_C
    q <- 0.02 + rise * (1 - read) + 0.002 * log(stages) + rnorm(length(stages), 0, sd)
    rows[[length(rows) + 1]] <- data.frame(stage = stages, read_first = read, read_mean = pmin(1, read + 0.1), q_old = q,
      TouchedFunctionShare = loc, TouchedFiles = round(1 + 3 * loc), TestFiles = if (g == "C") rep(c(0, 1), length.out = length(stages)) else 1,
      pair = as.character(p), group = as.integer(g == "T"), trial = paste0(p, "-", g), stringsAsFactors = FALSE)
  }
  do.call(rbind, rows)
}

# Without noise the estimates are the true slopes: read's coefficient is
# minus the rise; the interaction slope_T - slope_C.
exact <- simulate(4, 0.10, 0.02, sd = 0)
e <- ctx_estimate(exact)
check(near(e[["slope_C"]], -0.10) && near(e[["slope_T"]], -0.02) && near(e[["interaction"]], 0.08), "the slopes and the interaction without noise")

# A true interaction (C rises by 0.10, T by 0.02) is picked up: the interval
# excludes 0 on the hypothesised side and holds the true value.
with <- ctx_table(simulate(15, 0.10, 0.02), B = 300)
w <- with[with$measure == "read_first" & with$term == "interaction", ]
check(w$lo > 0 && w$lo <= 0.08 && 0.08 <= w$hi && w$n_pairs == 15 && w$failed == 0, "a true interaction: the interval is above 0 and holds 0.08")
check(all(c("read_first", "read_mean") %in% with$measure) && w$n_rows == 15 * 2 * 29, "both measures; the rows of stages 2..30")

# No interaction (both rise by 0.06): the interval holds 0.
without <- ctx_table(simulate(15, 0.06, 0.06), B = 300)
z <- without[without$measure == "read_first" & without$term == "interaction", ]
check(z$lo < 0 && 0 < z$hi, "no interaction: the interval holds 0")
s <- without[without$measure == "read_first" & without$term == "slope_C", ]
check(s$hi < 0, "the common slope is still found (negative)")

# Over several seeds, the true interaction is found every time and the
# absent one at most once in 5 (a 95% interval).
hits_with <- sum(vapply(1:5, function(i) { t <- ctx_table(simulate(15, 0.10, 0.02, seed = 10 + i), B = 200); t$lo[t$measure == "read_first" & t$term == "interaction"] > 0 }, logical(1)))
hits_without <- sum(vapply(1:5, function(i) { t <- ctx_table(simulate(15, 0.06, 0.06, seed = 20 + i), B = 200); t <- t[t$measure == "read_first" & t$term == "interaction", ]; t$lo > 0 || t$hi < 0 }, logical(1)))
check(hits_with == 5 && hits_without <= 1, sprintf("seeds: %d of 5 with, %d of 5 without", hits_with, hits_without))

# Pooled (the pilot): only the slope, no group.
pooled <- ctx_table(pool(simulate(6, 0.06, 0.06)), B = 100)
check(all(pooled$term == "slope") && all(pooled$hi[pooled$measure == "read_first"] < 0), "pooled: the common slope only")

# Not identified: one group only, or one value of the reading.
check(all(is.na(ctx_estimate(simulate(3, 0.1, 0.1)[simulate(3, 0.1, 0.1)$group == 1, ]))), "one group only: NA")
flat <- simulate(3, 0.1, 0.1); flat$read_first <- 0.5
check(all(is.na(ctx_estimate(flat))), "a constant reading: NA")
check(is.na(ctx_estimate(pool(flat))[["slope"]]), "pooled with a constant reading: NA")
check(all(is.na(boot_table(simulate(3, 0.1, 0.1)[0, ], ctx_estimate, B = 10)$estimate)), "no rows: NA without a failure")

# ---- auxiliary descriptions ----
loc <- locality_summary(simulate(4, 0.1, 0.1, sd = 0))
check(setequal(loc$group, c("T", "C")) && all(loc$trials == 4) && all(c("TouchedFunctionShare", "TouchedFiles") %in% loc$metric), "locality by group over the trials' means")
check(all(locality_summary(pool(simulate(2, 0.1, 0.1)))$group == "all"), "locality pooled")
# q_old rises with the unread share only where the change is not local.
sim <- simulate(10, 0, 0, sd = 0.002)
sim$q_old <- 0.02 + 0.1 * (1 - sim$read_first) * sim$TouchedFunctionShare + rnorm(nrow(sim), 0, 0.002)
lt <- local_table(sim, B = 200)
li <- lt[lt$locality == "TouchedFunctionShare" & lt$term == "interaction", ]
check(li$hi < 0 && near(li$estimate, -0.1, tol = 0.1), "the read slope steepens as the share of touched functions grows")
check(all(is.na(local_estimate(flat[0, ]))), "local model without rows: NA")
ts <- tests_summary(simulate(3, 0.1, 0.1, sd = 0))
check(setequal(ts$class, c("T", "C with tests", "C without tests")) && sum(ts$rows) == 3 * 2 * 29, "T and C with and without tests")
check(nrow(tests_summary(pool(simulate(2, 0.1, 0.1)))) == 0, "no test classes when pooled")

# ---- run_reading.R on the runs directory above ----
for (mode in c("groups", "pooled")) {
  o <- tempfile()
  status <- system2("Rscript", c(file.path(Sys.getenv("ANALYSIS_DIR", "."), "run_reading.R"), runs, o, mode, "20"), stdout = FALSE)
  files <- c("reading-rows.tsv", "reading-ctx.tsv", "reading-locality.tsv", "reading-local.tsv", "reading-tests.tsv")
  check(status == 0 && all(file.exists(file.path(o, files))), paste("run_reading.R", mode, "writes its tables"))
}

if (length(failures)) { cat(length(failures), "FAILED\n"); quit(status = 1) }
cat("all checks passed\n")
