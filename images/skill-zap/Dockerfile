# Skill image: ZAP. Build context is images/skill-zap. Tool versions live in versions.yaml (a test keeps the ARGs in step).
# owasp/zap2docker-stable is retired; ghcr.io/zaproxy/zaproxy is its maintained successor and ships the same scan scripts.
ARG ZAP_VERSION=2.17.0

FROM ghcr.io/zaproxy/zaproxy:${ZAP_VERSION}@sha256:781a2bdaea47324e7bab583e2263f21d257b0aee61ed51521a5be45f5f5081ef AS zap

FROM zap
ARG IMAGE_VERSION=1
ARG VCS_REF=unknown
LABEL org.opencontainers.image.title="forge-qa skill-zap" \
      org.opencontainers.image.description="FORGE-QA sandbox for DAST skills: OWASP ZAP and its baseline, API and full scan scripts" \
      org.opencontainers.image.source="https://bitbucket.org/ttec-digital-ip/hos-forgeqa" \
      org.opencontainers.image.vendor="FORGE-QA" \
      org.opencontainers.image.licenses="UNLICENSED" \
      org.opencontainers.image.version="${IMAGE_VERSION}" \
      org.opencontainers.image.revision="${VCS_REF}"
USER root
RUN apt-get update \
 && apt-get -y upgrade \
 && rm -rf /var/lib/apt/lists/* \
 && groupadd --gid 10001 skill \
 && useradd --uid 10001 --gid 10001 --no-create-home --home-dir /tmp --shell /bin/sh skill \
 && mkdir -p /workspace /zap/wrk && chown 10001:10001 /workspace && chmod 1777 /tmp /zap/wrk
ENV HOME=/tmp
USER 10001:10001
WORKDIR /workspace
