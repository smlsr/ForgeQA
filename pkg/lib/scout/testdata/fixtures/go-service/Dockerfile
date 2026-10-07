FROM golang:1.23 AS build
WORKDIR /src
COPY . .
RUN go build -o /orders ./cmd/api

FROM gcr.io/distroless/base-debian12
COPY --from=build /orders /orders
EXPOSE 8080
ENTRYPOINT ["/orders"]
