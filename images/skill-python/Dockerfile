# Skill image: Python. Build context is images/skill-python. Tool versions live in versions.yaml (a test keeps the ARGs in step).
ARG PYTHON_VERSION=3.12.7
ARG PYTEST_VERSION=8.3.3
ARG HTTPX_VERSION=0.27.2
ARG MUTMUT_VERSION=2.5.1
ARG SCHEMATHESIS_VERSION=3.39.7

FROM python:${PYTHON_VERSION}-slim-bookworm@sha256:60d9996b6a8a3689d36db740b49f4327be3be09a21122bd02fb8895abb38b50d AS venv
ARG PYTEST_VERSION
ARG HTTPX_VERSION
ARG MUTMUT_VERSION
ARG SCHEMATHESIS_VERSION
RUN python -m venv /opt/venv \
 && /opt/venv/bin/pip install --no-cache-dir \
      pytest==${PYTEST_VERSION} httpx==${HTTPX_VERSION} mutmut==${MUTMUT_VERSION} schemathesis==${SCHEMATHESIS_VERSION}

FROM python:${PYTHON_VERSION}-slim-bookworm@sha256:60d9996b6a8a3689d36db740b49f4327be3be09a21122bd02fb8895abb38b50d
ARG IMAGE_VERSION=1
ARG VCS_REF=unknown
LABEL org.opencontainers.image.title="forge-qa skill-python" \
      org.opencontainers.image.description="FORGE-QA sandbox for Python skills: python, pytest, httpx, mutmut, schemathesis" \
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
RUN groupadd --gid 10001 skill \
 && useradd --uid 10001 --gid 10001 --no-create-home --home-dir /tmp --shell /bin/sh skill \
 && mkdir -p /workspace && chown 10001:10001 /workspace && chmod 1777 /tmp
ENV HOME=/tmp PATH=/opt/venv/bin:$PATH PYTHONDONTWRITEBYTECODE=1 PYTHONPYCACHEPREFIX=/tmp/pycache \
    PIP_CACHE_DIR=/tmp/pip PYTEST_ADDOPTS="-p no:cacheprovider"
USER 10001:10001
WORKDIR /workspace
