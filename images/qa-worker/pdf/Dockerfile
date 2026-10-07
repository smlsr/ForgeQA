# PDF layer of the qa-worker image: headless Chromium plus the forge-qa-pdf
# wrapper that pkg/lib/reports calls for the monthly report.
# Build context is the repo root: docker build -f images/qa-worker/pdf/Dockerfile .
# The main worker Dockerfile (images/qa-worker/Dockerfile) can use this image as
# its base, or run install-chromium.sh in one of its own stages.
ARG BASE_IMAGE=debian:12-slim
FROM ${BASE_IMAGE}

COPY images/qa-worker/pdf/install-chromium.sh /usr/local/share/forge-qa/install-chromium.sh
COPY images/qa-worker/pdf/forge-qa-pdf /usr/local/bin/forge-qa-pdf
RUN chmod 0755 /usr/local/share/forge-qa/install-chromium.sh /usr/local/bin/forge-qa-pdf \
 && /usr/local/share/forge-qa/install-chromium.sh

ENV CHROMIUM_BIN=chromium
