# The trial records of an attempt directory of a runs directory and their
# groups (DR-109, decision 2; harness/layout): records named T and C before
# DR-109; after it, records with random names, which groups.tsv in the
# attempt directory maps to the groups ("<name>\t<T or C>" lines).

# A list of list(group, dir), T first.
attempt_trials <- function(attempt) {
  f <- file.path(attempt, "groups.tsv")
  if (!file.exists(f)) return(lapply(c("T", "C"), function(g) list(group = g, dir = file.path(attempt, g))))
  m <- read.delim(f, header = FALSE, col.names = c("name", "group"), colClasses = "character")
  if (nrow(m) != 2 || !setequal(m$group, c("T", "C"))) stop("groups.tsv of ", basename(attempt), " does not name one trial of each group")
  lapply(c("T", "C"), function(g) list(group = g, dir = file.path(attempt, m$name[m$group == g])))
}

# The group of a record path: its last element in the old layout, its line
# of groups.tsv in the new one; NA otherwise.
record_group <- function(rec) {
  rec <- sub("/+$", "", rec)
  name <- basename(rec)
  if (name %in% c("T", "C")) return(name)
  f <- file.path(dirname(rec), "groups.tsv")
  if (!file.exists(f)) return(NA_character_)
  m <- read.delim(f, header = FALSE, col.names = c("name", "group"), colClasses = "character")
  g <- m$group[m$name == name]
  if (length(g) == 1) g else NA_character_
}
