# syntax=docker/dockerfile:1.7
#
# extras / proxy-helper（SOCKS5 / HTTP 代理，监听 8111）
#
# 构建上下文必须是仓库根目录：
#   docker build -f apps/ProxyHelper/Dockerfile -t extras/proxy-helper:0.4.19 .

FROM golang:1.25-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ENV CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH}
WORKDIR /src

COPY common/go.mod common/go.sum ./common/
COPY apps/ProxyHelper/go.mod apps/ProxyHelper/go.sum ./apps/ProxyHelper/
RUN cd apps/ProxyHelper && go mod download

COPY common/ ./common/
COPY apps/ProxyHelper/ ./apps/ProxyHelper/

WORKDIR /src/apps/ProxyHelper
RUN go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/app .

RUN apk add --no-cache ca-certificates tzdata

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

WORKDIR /app
COPY --from=builder /out/app /app/app
COPY --chown=65532:65532 apps/ProxyHelper/configs /app/configs

ENV TZ=Asia/Shanghai
USER 65532:65532
STOPSIGNAL SIGTERM
EXPOSE 8111
ENTRYPOINT ["/app/app"]
