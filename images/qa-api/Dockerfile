# Build context is the repo root: docker build -f images/qa-api/Dockerfile .
# Base images come from versions.yaml (compose passes GOLANG_IMAGE and DISTROLESS_IMAGE).
ARG GOLANG_IMAGE=golang:1.23.2
ARG DISTROLESS_IMAGE=gcr.io/distroless/static-debian12:nonroot

FROM ${GOLANG_IMAGE} AS build
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X main.version=${VERSION}" \
    -o /out/qa-api ./cmd/qa-api

FROM ${DISTROLESS_IMAGE}
COPY --from=build /out/qa-api /qa-api
USER nonroot:nonroot
EXPOSE 8080
ENV QA_HTTP_ADDR=:8080
ENTRYPOINT ["/qa-api"]
