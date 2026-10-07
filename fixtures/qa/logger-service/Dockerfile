FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/logger-service .

FROM alpine:3.20
COPY --from=build /out/logger-service /usr/local/bin/logger-service

CMD ["logger-service"]
