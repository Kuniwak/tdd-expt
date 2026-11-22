source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "design.R"))
failures <- character()
check <- function(ok, what) { cat(if (ok) "PASS" else "FAIL", what, "\n"); if (!ok) failures <<- c(failures, what) }

row <- function(stage, ...) { r <- data.frame(stage = stage); v <- list(...); for (n in names(v)) r[[n]] <- v[[n]]; r }
# F1: T wins SLOC and McCabeSum, loses McCabeMax -> T wins F1. F3 tie. F4: C wins. F5: T wins Coverage.
t <- row(5, SLOC = 10, McCabeSum = 5, McCabeMax = 4, Duplication = 0.1, TypeEscapes = 3, Coverage = 0.9)
c <- row(5, SLOC = 12, McCabeSum = 6, McCabeMax = 3, Duplication = 0.1, TypeEscapes = 1, Coverage = 0.8)
check(stage_score(t, c) == 1, "score = F1 (T) + F5 (T) - F4 (C) = 1")
check(metric_win(NA, 1, -1) == 0, "a missing value is a tie")
t2 <- rbind(row(4, SLOC = 1), row(5, SLOC = 1)); c2 <- row(4, SLOC = 2)
check(pair_score(t2, c2) == 1, "the pair score uses the last stage both completed")
s <- sign_test(c(1, 2, 1, -1, 0, 3, 1, 1, 1, 2))
check(s$n == 9 && s$positive == 8 && abs(s$p - binom.test(8, 9)$p.value) < 1e-12, "sign test drops ties")
if (length(failures) > 0) quit(status = 1)
cat("all checks passed\n")
