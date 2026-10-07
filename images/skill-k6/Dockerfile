# Skill image: k6. Build context is images/skill-k6. Tool versions live in versions.yaml (a test keeps the ARGs in step).
ARG K6_VERSION=v0.54.0

FROM grafana/k6:${K6_VERSION#v}@sha256:1f40432b1cbe7234e977f96c362c9bc550a2d2b583d014dd8669fe40d3e9e755 AS k6

FROM alpine:3.20.3@sha256:1e42bbe2508154c9126d48c2b8a75420c3544343bf86fd041fb7527e017a4b4a
ARG IMAGE_VERSION=1
ARG VCS_REF=unknown
LABEL org.opencontainers.image.title="forge-qa skill-k6" \
      org.opencontainers.image.description="FORGE-QA sandbox for load-test skills: k6" \
      org.opencontainers.image.source="https://bitbucket.org/ttec-digital-ip/hos-forgeqa" \
      org.opencontainers.image.vendor="FORGE-QA" \
      org.opencontainers.image.licenses="UNLICENSED" \
      org.opencontainers.image.version="${IMAGE_VERSION}" \
      org.opencontainers.image.revision="${VCS_REF}"
COPY --from=k6 /usr/bin/k6 /usr/local/bin/k6
RUN apk upgrade --no-cache \
 && addgroup -g 10001 skill \
 && adduser -D -u 10001 -G skill -h /tmp -H -s /bin/sh skill \
 && mkdir -p /workspace && chown 10001:10001 /workspace && chmod 1777 /tmp
ENV HOME=/tmp
USER 10001:10001
WORKDIR /workspace
