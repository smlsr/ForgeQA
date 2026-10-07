# Build context is the repo root: docker build -f images/qa-egress/Dockerfile .
# Base images come from versions.yaml (same ARGs as images/qa-api/Dockerfile).
ARG GOLANG_IMAGE=golang:1.23.2
ARG DISTROLESS_IMAGE=gcr.io/distroless/static-debian12:nonroot

FROM ${GOLANG_IMAGE} AS build
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w" \
    -o /out/qa-egress ./cmd/qa-egress

FROM ${DISTROLESS_IMAGE}
COPY --from=build /out/qa-egress /qa-egress
USER nonroot:nonroot
EXPOSE 3128
ENV QA_EGRESS_ADDR=:3128
ENTRYPOINT ["/qa-egress"]
