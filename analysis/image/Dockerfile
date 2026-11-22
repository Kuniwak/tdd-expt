# syntax=docker/dockerfile:1
# Analysis image (formal-plan.md 2, DR-088): R with pinned packages. The
# package repository is a dated snapshot, so every build gets the same versions.
FROM rocker/r-ver:4.5.1
ENV CRAN_SNAPSHOT=https://packagemanager.posit.co/cran/2026-11-01
RUN Rscript -e 'options(repos = c(CRAN = Sys.getenv("CRAN_SNAPSHOT")), Ncpus = 4); \
  install.packages(c("TMB", "nlme", "GLMMadaptive", "jsonlite")); \
  for (p in c("TMB", "nlme", "GLMMadaptive", "jsonlite")) { \
    if (!requireNamespace(p, quietly = TRUE)) stop("missing package: ", p); \
    cat(p, as.character(packageVersion(p)), "\n") }'
WORKDIR /analysis
