FROM golang:1.23-alpine AS build
WORKDIR /src
COPY . .
RUN go mod init example.com/forge-qa-fixtures/voice-mock && CGO_ENABLED=0 go build -o /out/voice-mock .

FROM alpine:3.20
COPY --from=build /out/voice-mock /usr/local/bin/voice-mock
ENTRYPOINT ["voice-mock"]
