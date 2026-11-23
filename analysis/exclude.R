# Taking pairs out of the analysis input for the sensitivity analyses
# (formal-plan.md 3.6; assumptions G45 and G70):
#   host: a pair whose accepted attempt the host monitor marked (G45 as the
#         owner revised it: Docker memory at 90% or more of the VM, host
#         pressure at level 2 or more, an OOM event, or a new VM PID);
#   typescript: a pair one of whose trials' body loads the typescript
#         package (formal-plan.md 3.6, A12; replay-summary.json of
#         harness/cmd/replay).
# The main analysis keeps every accepted pair (ITT). Both marks are per pair
# and read no group label: the T and C records of a pair are read alike and
# joined with "or".

`%||%` <- function(a, b) if (is.null(a)) b else a

# The records of an attempt in either layout (DR-109); the marks read no
# group.
source(file.path(Sys.getenv("ANALYSIS_DIR", "."), "records.R"))

# The accepted pairs of a runs directory (done.txt: "<pair> <type> <attempt>").
read_done <- function(runs) {
  read.table(file.path(runs, "done.txt"), col.names = c("pair", "type", "attempt"), colClasses = "character")
}

# The marks of the accepted pairs: pair, host (TRUE, FALSE, or NA without the
# monitor's report), host_conditions (the conditions met, "" if none) and
# typescript (TRUE, FALSE, or NA when neither trial has replay-summary.json).
# hostmon is the TSV of harness/cmd/hostmon-report, or NULL.
exclusion_marks <- function(runs, hostmon = NULL) {
  done <- read_done(runs)
  host <- if (!is.null(hostmon)) read.delim(hostmon, colClasses = "character") else NULL
  rows <- lapply(seq_len(nrow(done)), function(i) {
    p <- done$pair[i]; att <- sub("^attempt", "", done$attempt[i])
    h <- NA; cond <- ""
    if (!is.null(host)) {
      r <- host[host$pair == p & host$attempt == att, , drop = FALSE]
      if (nrow(r) > 0) { cond <- if (r$exceeded[1] == "-") "" else r$exceeded[1]; h <- nzchar(cond) }
    }
    ts <- vapply(attempt_trials(file.path(runs, paste0("pair", p), done$attempt[i])), function(tr) {
      f <- file.path(tr$dir, "replay-summary.json")
      if (!file.exists(f)) return(NA)
      isTRUE(jsonlite::fromJSON(f)$imports_typescript)
    }, logical(1))
    data.frame(pair = p, host = h, host_conditions = cond,
               typescript = if (all(is.na(ts))) NA else any(ts, na.rm = TRUE), stringsAsFactors = FALSE)
  })
  do.call(rbind, rows)
}

# The pairs a sensitivity analysis leaves out: "host", "typescript", or
# "both". A pair whose mark is unknown (NA) is kept.
excluded_pairs <- function(marks, which = c("host", "typescript", "both")) {
  which <- match.arg(which)
  out <- switch(which,
    host = marks$pair[marks$host %in% TRUE],
    typescript = marks$pair[marks$typescript %in% TRUE],
    both = marks$pair[marks$host %in% TRUE | marks$typescript %in% TRUE])
  sort(unique(out))
}

# Drops the rows of the given pairs from any analysis input with a pair column.
drop_pairs <- function(d, pairs) {
  d[!as.character(d$pair) %in% as.character(pairs), , drop = FALSE]
}

# The counts to report with a sensitivity analysis (G45: the number of marked
# pairs and the conditions; 3.6: the number of pairs with a typescript mark).
mark_counts <- function(marks) {
  cond <- unlist(strsplit(marks$host_conditions[marks$host %in% TRUE], ","))
  c(pairs = nrow(marks), host = sum(marks$host %in% TRUE), host_unknown = sum(is.na(marks$host)),
    typescript = sum(marks$typescript %in% TRUE), typescript_unknown = sum(is.na(marks$typescript)),
    vapply(c("vm-mem", "pressure", "oom", "vm-pid"), function(k) sum(cond == k), numeric(1)))
}
