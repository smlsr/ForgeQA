# Skill image: Node. Build context is images/skill-node. Tool versions live in versions.yaml (a test keeps the ARGs in step).
ARG NODE_VERSION=20.18.1
ARG PNPM_VERSION=9.15.9
ARG VITEST_VERSION=2.1.9
ARG PROMPTFOO_VERSION=0.99.1
ARG STRYKER_VERSION=8.7.1
ARG SPECTRAL_VERSION=6.15.0
ARG AJV_CLI_VERSION=5.0.0

FROM node:${NODE_VERSION}-bookworm-slim@sha256:b2c8e0eb8a6aeeae33b2711f8f516003e27ee45804e270468d937b3214f2f0cc AS tools
ARG PNPM_VERSION
ARG VITEST_VERSION
ARG PROMPTFOO_VERSION
ARG STRYKER_VERSION
ARG SPECTRAL_VERSION
ARG AJV_CLI_VERSION
RUN npm install --global --prefix /opt/tools --no-audit --no-fund \
      pnpm@${PNPM_VERSION} \
      vitest@${VITEST_VERSION} \
      promptfoo@${PROMPTFOO_VERSION} \
      @stryker-mutator/core@${STRYKER_VERSION} \
      @stoplight/spectral-cli@${SPECTRAL_VERSION} \
      ajv-cli@${AJV_CLI_VERSION} \
 && npm cache clean --force

FROM node:${NODE_VERSION}-bookworm-slim@sha256:b2c8e0eb8a6aeeae33b2711f8f516003e27ee45804e270468d937b3214f2f0cc
ARG IMAGE_VERSION=1
ARG VCS_REF=unknown
LABEL org.opencontainers.image.title="forge-qa skill-node" \
      org.opencontainers.image.description="FORGE-QA sandbox for Node skills: node, pnpm, vitest, promptfoo, Stryker, spectral, ajv" \
      org.opencontainers.image.source="https://bitbucket.org/ttec-digital-ip/hos-forgeqa" \
      org.opencontainers.image.vendor="FORGE-QA" \
      org.opencontainers.image.licenses="UNLICENSED" \
      org.opencontainers.image.version="${IMAGE_VERSION}" \
      org.opencontainers.image.revision="${VCS_REF}"
RUN apt-get update \
 && apt-get -y upgrade \
 && apt-get install -y --no-install-recommends git ca-certificates \
 && rm -rf /var/lib/apt/lists/*
COPY --from=tools /opt/tools /opt/tools
RUN groupadd --gid 10001 skill \
 && useradd --uid 10001 --gid 10001 --no-create-home --home-dir /tmp --shell /bin/sh skill \
 && mkdir -p /workspace && chown 10001:10001 /workspace && chmod 1777 /tmp
ENV HOME=/tmp PATH=/opt/tools/bin:$PATH NODE_PATH=/opt/tools/lib/node_modules \
    npm_config_cache=/tmp/.npm PNPM_HOME=/tmp/pnpm PROMPTFOO_DISABLE_TELEMETRY=1
USER 10001:10001
WORKDIR /workspace
