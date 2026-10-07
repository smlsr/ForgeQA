# Pipeline worker image: cmd/qa-worker plus the code-analysis tools every stage may call
# (oasdiff, ripgrep, tree-sitter grammars). Build context is the repo root:
#   docker buildx build -f images/qa-worker/Dockerfile .
# Tool versions live in versions.yaml (a test keeps the ARGs in step). Later tickets add
# their own tools under images/qa-worker/ (code-tools, pdf, harness) in their own stages.
ARG OASDIFF_VERSION=v1.10.25
ARG TS_GO_VERSION=v0.23.1
ARG TS_PYTHON_VERSION=v0.23.2
ARG TS_JAVASCRIPT_VERSION=v0.23.0
ARG TS_TYPESCRIPT_VERSION=v0.23.0
ARG TS_JAVA_VERSION=v0.23.2

FROM golang:1.23.2-bookworm@sha256:2341ddffd3eddb72e0aebab476222fbc24d4a507c4d490a51892ec861bdb71fc AS gobuild
ARG VERSION=dev
ARG OASDIFF_VERSION
ENV CGO_ENABLED=0 GOFLAGS=-trimpath
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -ldflags "-s -w -X main.version=${VERSION}" -o /out/qa-worker ./cmd/qa-worker \
 && GOBIN=/out go install -ldflags "-s -w -X github.com/tufin/oasdiff/build.Version=${OASDIFF_VERSION}" github.com/tufin/oasdiff@${OASDIFF_VERSION}

FROM debian:bookworm-slim@sha256:7c7b2c966bc9ee8cedfeef67e0e279108992c77681fa595db4a9d65c06ccc587 AS grammars
ARG TS_GO_VERSION
ARG TS_PYTHON_VERSION
ARG TS_JAVASCRIPT_VERSION
ARG TS_TYPESCRIPT_VERSION
ARG TS_JAVA_VERSION
RUN apt-get update \
 && apt-get install -y --no-install-recommends gcc libc6-dev curl ca-certificates \
 && rm -rf /var/lib/apt/lists/*
WORKDIR /build
# Each grammar compiles to /opt/tree-sitter/lib/<name>.so; GRAMMARS lists "<name> <tag>" for the smoke test.
RUN set -eu; mkdir -p /opt/tree-sitter/lib; : > /opt/tree-sitter/GRAMMARS; \
    build() { name=$1; repo=$2; tag=$3; subdir=$4; \
      curl -fsSL "https://github.com/tree-sitter/${repo}/archive/refs/tags/${tag}.tar.gz" | tar -xz; \
      src="${repo}-${tag#v}/${subdir}src"; files="$src/parser.c"; \
      if [ -f "$src/scanner.c" ]; then files="$files $src/scanner.c"; fi; \
      gcc -shared -fPIC -O2 -I "$src" $files -o "/opt/tree-sitter/lib/${name}.so"; \
      echo "tree-sitter-${name} ${tag}" >> /opt/tree-sitter/GRAMMARS; }; \
    build go tree-sitter-go "${TS_GO_VERSION}" ""; \
    build python tree-sitter-python "${TS_PYTHON_VERSION}" ""; \
    build javascript tree-sitter-javascript "${TS_JAVASCRIPT_VERSION}" ""; \
    build typescript tree-sitter-typescript "${TS_TYPESCRIPT_VERSION}" "typescript/"; \
    build tsx tree-sitter-typescript "${TS_TYPESCRIPT_VERSION}" "tsx/"; \
    build java tree-sitter-java "${TS_JAVA_VERSION}" ""

FROM debian:bookworm-slim@sha256:7c7b2c966bc9ee8cedfeef67e0e279108992c77681fa595db4a9d65c06ccc587
ARG IMAGE_VERSION=1
ARG VCS_REF=unknown
LABEL org.opencontainers.image.title="forge-qa qa-worker" \
      org.opencontainers.image.description="FORGE-QA pipeline worker with oasdiff, ripgrep and tree-sitter grammars" \
      org.opencontainers.image.source="https://bitbucket.org/ttec-digital-ip/hos-forgeqa" \
      org.opencontainers.image.vendor="FORGE-QA" \
      org.opencontainers.image.licenses="UNLICENSED" \
      org.opencontainers.image.version="${IMAGE_VERSION}" \
      org.opencontainers.image.revision="${VCS_REF}"
RUN apt-get update \
 && apt-get -y upgrade \
 && apt-get install -y --no-install-recommends ripgrep git ca-certificates \
 && rm -rf /var/lib/apt/lists/*
COPY --from=gobuild /out/qa-worker /out/oasdiff /usr/local/bin/
COPY --from=grammars /opt/tree-sitter /opt/tree-sitter
RUN groupadd --gid 10001 skill \
 && useradd --uid 10001 --gid 10001 --no-create-home --home-dir /tmp --shell /bin/sh skill \
 && mkdir -p /workspace && chown 10001:10001 /workspace && chmod 1777 /tmp
ENV HOME=/tmp
USER 10001:10001
WORKDIR /workspace
