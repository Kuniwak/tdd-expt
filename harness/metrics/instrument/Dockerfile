# The agent image plus the pinned instrumenter for the F5 measurements.
FROM tdd-expt-agent:latest
USER root
COPY package.json package-lock.json instrument.mjs wrap.mjs /opt/instrument/
RUN cd /opt/instrument && npm ci --ignore-scripts --no-audit --no-fund --registry https://registry.npmjs.org/
USER dev
