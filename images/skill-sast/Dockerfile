# Skill image: SAST. Build context is images/skill-sast. Tool versions live in versions.yaml (a test keeps the ARGs in step).
ARG SEMGREP_VERSION=1.97.0
ARG GITLEAKS_VERSION=8.21.2
ARG TRIVY_VERSION=0.57.1

FROM zricethezav/gitleaks:v${GITLEAKS_VERSION}@sha256:0e99e8821643ea5b235718642b93bb32486af9c8162c8b8731f7cbdc951a7f46 AS gitleaks

FROM aquasec/trivy:${TRIVY_VERSION}@sha256:5c59e08f980b5d4d503329773480fcea2c9bdad7e381d846fbf9f2ecb8050f6b AS trivy

FROM python:3.12.7-slim-bookworm@sha256:60d9996b6a8a3689d36db740b49f4327be3be09a21122bd02fb8895abb38b50d AS venv
ARG SEMGREP_VERSION
RUN python -m venv /opt/venv \
 && /opt/venv/bin/pip install --no-cache-dir "setuptools<81" semgrep==${SEMGREP_VERSION}

FROM python:3.12.7-slim-bookworm@sha256:60d9996b6a8a3689d36db740b49f4327be3be09a21122bd02fb8895abb38b50d
ARG IMAGE_VERSION=1
ARG VCS_REF=unknown
LABEL org.opencontainers.image.title="forge-qa skill-sast" \
      org.opencontainers.image.description="FORGE-QA sandbox for static-analysis skills: semgrep, gitleaks, trivy" \
      org.opencontainers.image.source="https://bitbucket.org/ttec-digital-ip/hos-forgeqa" \
      org.opencontainers.image.vendor="FORGE-QA" \
      org.opencontainers.image.licenses="UNLICENSED" \
      org.opencontainers.image.version="${IMAGE_VERSION}" \
      org.opencontainers.image.revision="${VCS_REF}"
RUN apt-get update \
 && apt-get -y upgrade \
 && apt-get install -y --no-install-recommends git ca-certificates \
 && rm -rf /var/lib/apt/lists/*
COPY --from=venv /opt/venv /opt/venv
COPY --from=gitleaks /usr/bin/gitleaks /usr/local/bin/gitleaks
COPY --from=trivy /usr/local/bin/trivy /usr/local/bin/trivy
RUN groupadd --gid 10001 skill \
 && useradd --uid 10001 --gid 10001 --no-create-home --home-dir /tmp --shell /bin/sh skill \
 && mkdir -p /workspace && chown 10001:10001 /workspace && chmod 1777 /tmp
ENV HOME=/tmp PATH=/opt/venv/bin:$PATH TRIVY_CACHE_DIR=/tmp/trivy SEMGREP_SEND_METRICS=off \
    SEMGREP_ENABLE_VERSION_CHECK=0 PYTHONDONTWRITEBYTECODE=1
USER 10001:10001
WORKDIR /workspace
