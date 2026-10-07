# Skill image: voice. Build context is images/skill-voice. Tool versions live in versions.yaml (a test keeps the ARGs in step).
# twoway: the default is the voice-mock script in ./voice-mock. To ship the ADDI build instead run
#   docker buildx build --build-context twoway=<dir holding the twoway binary> images/skill-voice
# and set the twoway version in versions.yaml to that build's version.
ARG TWOWAY_VERSION=0.1.0-voice-mock
ARG GOTESTSUM_VERSION=v1.12.0

FROM golang:1.23.2-bookworm@sha256:2341ddffd3eddb72e0aebab476222fbc24d4a507c4d490a51892ec861bdb71fc AS gotestsum
ARG GOTESTSUM_VERSION
RUN CGO_ENABLED=0 GOBIN=/out go install -trimpath -ldflags "-s -w -X gotest.tools/gotestsum/cmd.version=${GOTESTSUM_VERSION}" gotest.tools/gotestsum@${GOTESTSUM_VERSION}

FROM debian:bookworm-slim@sha256:7c7b2c966bc9ee8cedfeef67e0e279108992c77681fa595db4a9d65c06ccc587 AS twoway
ARG TWOWAY_VERSION
COPY voice-mock/twoway /twoway
RUN sed -i "s/@TWOWAY_VERSION@/${TWOWAY_VERSION}/" /twoway && chmod 0755 /twoway

FROM debian:bookworm-slim@sha256:7c7b2c966bc9ee8cedfeef67e0e279108992c77681fa595db4a9d65c06ccc587
ARG IMAGE_VERSION=1
ARG VCS_REF=unknown
LABEL org.opencontainers.image.title="forge-qa skill-voice" \
      org.opencontainers.image.description="FORGE-QA sandbox for voice skills: twoway, sox, ffmpeg, gotestsum" \
      org.opencontainers.image.source="https://bitbucket.org/ttec-digital-ip/hos-forgeqa" \
      org.opencontainers.image.vendor="FORGE-QA" \
      org.opencontainers.image.licenses="UNLICENSED" \
      org.opencontainers.image.version="${IMAGE_VERSION}" \
      org.opencontainers.image.revision="${VCS_REF}"
RUN apt-get update \
 && apt-get -y upgrade \
 && apt-get install -y --no-install-recommends sox ffmpeg ca-certificates \
 && rm -rf /var/lib/apt/lists/*
COPY --from=twoway /twoway /usr/local/bin/twoway
COPY --from=gotestsum /out/gotestsum /usr/local/bin/gotestsum
RUN groupadd --gid 10001 skill \
 && useradd --uid 10001 --gid 10001 --no-create-home --home-dir /tmp --shell /bin/sh skill \
 && mkdir -p /workspace && chown 10001:10001 /workspace && chmod 1777 /tmp
ENV HOME=/tmp \
    QA_TWOWAY_BIN=/usr/local/bin/twoway
USER 10001:10001
WORKDIR /workspace
