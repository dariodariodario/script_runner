# Multi-arch build (amd64/arm64) using buildx
# Usage examples:
#   docker buildx build --platform linux/amd64 -t scriptrunner:latest-amd64 --load .
#   docker buildx build --platform linux/arm64 -t scriptrunner:latest-arm64 --load .

FROM --platform=$BUILDPLATFORM golang:1.22-alpine AS builder
RUN apk add --no-cache git
WORKDIR /src
COPY go.mod ./
COPY . .
ARG TARGETOS
ARG TARGETARCH
ENV CGO_ENABLED=0
RUN GOOS=$TARGETOS GOARCH=$TARGETARCH go build -ldflags "-s -w" -o /out/scriptrunner ./cmd/scriptrunner

FROM alpine:3.19
RUN apk add --no-cache bash git ca-certificates && update-ca-certificates
WORKDIR /app
COPY --from=builder /out/scriptrunner /usr/local/bin/scriptrunner
EXPOSE 9999
# Expect config mounted at /data/config.conf by default
ENV SR_CONFIG=/data/config.conf
VOLUME ["/data"]
CMD ["sh", "-c", "exec scriptrunner -config ${SR_CONFIG}"]

