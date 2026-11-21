# syntax=docker/dockerfile:1
# Agent workspace image (formal-plan.md 3.6, appendix A.0). The scoring
# container uses the same image without network. The build context is this
# directory only; no experiment information goes into the image.
FROM ubuntu:24.04@sha256:2198e4c65076e9cb0b3d695219df667c0e3b0072da64ca3c2648aca17dcecaf5

SHELL ["/bin/bash", "-o", "pipefail", "-c"]
ARG TARGETARCH
ENV DEBIAN_FRONTEND=noninteractive LANG=C.UTF-8 LC_ALL=C.UTF-8

RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl git xz-utils procps less libatomic1 \
 && rm -rf /var/lib/apt/lists/* \
 && (userdel -r ubuntu 2>/dev/null || true) \
 && useradd -m -u 1000 -s /bin/bash dev

ARG NODE_VERSION=v26.13.0
ARG NODE_SHA256_arm64=406fe3fbde1c054adff8b297c16fdb5af6659db327c1ac8acd46b56ef1af9a92
ARG NODE_SHA256_amd64=d28a96af6c38596f6d9d97c0ee531c13d238d757742387d1928de822d959e997
RUN set -eu; \
    case "$TARGETARCH" in arm64) a=arm64; s=$NODE_SHA256_arm64;; amd64) a=x64; s=$NODE_SHA256_amd64;; *) exit 1;; esac; \
    curl -sSfL -o /tmp/node.tar.xz "https://nodejs.org/dist/${NODE_VERSION}/node-${NODE_VERSION}-linux-${a}.tar.xz"; \
    echo "$s  /tmp/node.tar.xz" | sha256sum -c -; \
    tar -xJf /tmp/node.tar.xz -C /usr/local --strip-components=1 --no-same-owner; \
    rm -f /tmp/node.tar.xz; node --version

# Global tsc and Claude Code (appendix A.0, formal-plan.md 3.6). npm then goes
# through the denylist proxy that the network namespace provides.
ARG TYPESCRIPT_VERSION=5.6.3
ARG CLAUDE_CODE_VERSION=2.1.330
RUN npm install -g "typescript@${TYPESCRIPT_VERSION}" "@anthropic-ai/claude-code@${CLAUDE_CODE_VERSION}" \
 && npm cache clean --force && rm -rf /root/.npm \
 && tsc --version && claude --version \
 && echo "registry=http://127.0.0.1:4873/" > /usr/local/etc/npmrc

COPY hooks/snapshot.sh /usr/local/lib/harness/snapshot.sh
RUN chmod 755 /usr/local/lib/harness/snapshot.sh

USER dev
WORKDIR /home/dev
COPY --chown=dev:dev skel/.gitconfig /home/dev/.gitconfig
COPY --chown=dev:dev skel/.claude.json /home/dev/.claude.json
COPY --chown=dev:dev skel/.claude/settings.json /home/dev/.claude/settings.json
RUN mkdir -p /home/dev/work
WORKDIR /home/dev/work
CMD ["sleep", "infinity"]
