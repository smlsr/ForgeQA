# Skill image: UI. Build context is images/skill-ui. Tool versions live in versions.yaml (a test keeps the ARGs in step).
# The Playwright base image carries chromium, firefox and webkit under /ms-playwright.
# Playwright MCP is pinned to a release whose bundled playwright is overridden to PLAYWRIGHT_VERSION,
# so every tool shares the browsers of the base image.
ARG PLAYWRIGHT_VERSION=1.56.1
ARG AXE_CORE_VERSION=4.10.2
ARG LOST_PIXEL_VERSION=3.22.0
ARG PLAYWRIGHT_MCP_VERSION=0.0.40

FROM mcr.microsoft.com/playwright:v${PLAYWRIGHT_VERSION}-jammy@sha256:d518367161e599b64e4e8b83ff180be45bfe22efb78dde77fc4c2942340fe8ca AS tools
ARG PLAYWRIGHT_VERSION
ARG AXE_CORE_VERSION
ARG LOST_PIXEL_VERSION
ARG PLAYWRIGHT_MCP_VERSION
WORKDIR /opt/tools
RUN printf '{"name":"skill-ui-tools","private":true,"dependencies":{"@playwright/test":"%s","axe-core":"%s","lost-pixel":"%s","@playwright/mcp":"%s"},"overrides":{"playwright":"%s","playwright-core":"%s"}}' \
      "${PLAYWRIGHT_VERSION}" "${AXE_CORE_VERSION}" "${LOST_PIXEL_VERSION}" "${PLAYWRIGHT_MCP_VERSION}" "${PLAYWRIGHT_VERSION}" "${PLAYWRIGHT_VERSION}" > package.json \
 && npm install --omit=dev --no-audit --no-fund \
 && npm cache clean --force

FROM mcr.microsoft.com/playwright:v${PLAYWRIGHT_VERSION}-jammy@sha256:d518367161e599b64e4e8b83ff180be45bfe22efb78dde77fc4c2942340fe8ca
ARG IMAGE_VERSION=1
ARG VCS_REF=unknown
LABEL org.opencontainers.image.title="forge-qa skill-ui" \
      org.opencontainers.image.description="FORGE-QA sandbox for UI skills: Playwright with chromium, firefox and webkit, axe-core, Lost Pixel, ffmpeg, Xvfb, Playwright MCP" \
      org.opencontainers.image.source="https://bitbucket.org/ttec-digital-ip/hos-forgeqa" \
      org.opencontainers.image.vendor="FORGE-QA" \
      org.opencontainers.image.licenses="UNLICENSED" \
      org.opencontainers.image.version="${IMAGE_VERSION}" \
      org.opencontainers.image.revision="${VCS_REF}"
RUN apt-get update \
 && apt-get -y upgrade \
 && apt-get install -y --no-install-recommends ffmpeg xvfb ca-certificates \
 && rm -rf /var/lib/apt/lists/*
COPY --from=tools /opt/tools /opt/tools
RUN groupadd --gid 10001 skill \
 && useradd --uid 10001 --gid 10001 --no-create-home --home-dir /tmp --shell /bin/sh skill \
 && mkdir -p /workspace && chown 10001:10001 /workspace && chmod 1777 /tmp
ENV HOME=/tmp PATH=/opt/tools/node_modules/.bin:$PATH NODE_PATH=/opt/tools/node_modules \
    PLAYWRIGHT_BROWSERS_PATH=/ms-playwright npm_config_cache=/tmp/.npm
USER 10001:10001
WORKDIR /workspace
