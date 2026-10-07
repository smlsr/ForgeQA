FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/go-service .

FROM alpine:3.20
COPY --from=build /out/go-service /usr/local/bin/go-service
EXPOSE 8085
CMD ["go-service"]
