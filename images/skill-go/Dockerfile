# Skill image: Go. Build context is images/skill-go. Tool versions live in versions.yaml (a test keeps the ARGs in step).
ARG GO_VERSION=1.23.2
ARG GOTESTSUM_VERSION=v1.12.0
ARG GREMLINS_VERSION=v0.5.0
ARG OASDIFF_VERSION=v1.10.25

FROM golang:${GO_VERSION}-bookworm@sha256:2341ddffd3eddb72e0aebab476222fbc24d4a507c4d490a51892ec861bdb71fc AS tools
ARG GOTESTSUM_VERSION
ARG GREMLINS_VERSION
ARG OASDIFF_VERSION
ENV GOBIN=/out CGO_ENABLED=0 GOFLAGS=-trimpath
RUN go install -ldflags "-s -w -X gotest.tools/gotestsum/cmd.version=${GOTESTSUM_VERSION}" gotest.tools/gotestsum@${GOTESTSUM_VERSION} \
 && go install -ldflags "-s -w -X main.version=${GREMLINS_VERSION}" github.com/go-gremlins/gremlins/cmd/gremlins@${GREMLINS_VERSION} \
 && go install -ldflags "-s -w -X github.com/tufin/oasdiff/build.Version=${OASDIFF_VERSION}" github.com/tufin/oasdiff@${OASDIFF_VERSION}

FROM golang:${GO_VERSION}-bookworm@sha256:2341ddffd3eddb72e0aebab476222fbc24d4a507c4d490a51892ec861bdb71fc
ARG IMAGE_VERSION=1
ARG VCS_REF=unknown
LABEL org.opencontainers.image.title="forge-qa skill-go" \
      org.opencontainers.image.description="FORGE-QA sandbox for Go skills: go, gotestsum, gremlins, oasdiff, ripgrep, git" \
      org.opencontainers.image.source="https://bitbucket.org/ttec-digital-ip/hos-forgeqa" \
      org.opencontainers.image.vendor="FORGE-QA" \
      org.opencontainers.image.licenses="UNLICENSED" \
      org.opencontainers.image.version="${IMAGE_VERSION}" \
      org.opencontainers.image.revision="${VCS_REF}"
RUN apt-get update \
 && apt-get -y upgrade \
 && apt-get install -y --no-install-recommends git ripgrep ca-certificates \
 && rm -rf /var/lib/apt/lists/*
COPY --from=tools /out/ /usr/local/bin/
RUN groupadd --gid 10001 skill \
 && useradd --uid 10001 --gid 10001 --no-create-home --home-dir /tmp --shell /bin/sh skill \
 && mkdir -p /workspace && chown 10001:10001 /workspace && chmod 1777 /tmp
ENV HOME=/tmp GOPATH=/tmp/go GOCACHE=/tmp/go-build GOTOOLCHAIN=local GOFLAGS=-buildvcs=false
USER 10001:10001
WORKDIR /workspace
