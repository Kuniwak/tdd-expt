# syntax=docker/dockerfile:1
# npm denylist proxy (formal-plan.md 3.6). Build context: the harness module.
FROM golang:1.26.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY npmproxy ./npmproxy
COPY cmd/npmproxy ./cmd/npmproxy
RUN CGO_ENABLED=0 go build -trimpath -o /npmproxy ./cmd/npmproxy

FROM alpine:3.22@sha256:49340b346798875b5592e5d420241f2f9cfba5f47e62ebb1446a1b34734e898f
RUN apk add --no-cache ca-certificates && adduser -D -u 2000 proxy
COPY --from=build /npmproxy /usr/local/bin/npmproxy
USER proxy
ENTRYPOINT ["/usr/local/bin/npmproxy"]
