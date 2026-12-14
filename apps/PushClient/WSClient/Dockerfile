# syntax=docker/dockerfile:1.7
#
# extras / pushclient-ws（Push WebSocket 客户端示例，不监听端口）
#
# 构建上下文必须是仓库根目录：
#   docker build -f apps/PushClient/WSClient/Dockerfile -t extras/pushclient-ws:0.4.19 .
#
# module 只依赖 github.com/mangenotwork/gathertool，没有 common replace。
# WebSocket 地址通过 PUSH_WS_URL 覆盖（默认 192.168.0.9:1241，path 固定 /ws）。

FROM golang:1.25-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ENV CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH}
WORKDIR /src/app

COPY apps/PushClient/WSClient/go.mod apps/PushClient/WSClient/go.sum ./
RUN go mod download
COPY apps/PushClient/WSClient/ ./

RUN go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/app .

RUN apk add --no-cache ca-certificates tzdata

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

WORKDIR /app
COPY --from=builder /out/app /app/app

ENV TZ=Asia/Shanghai \
    PUSH_WS_URL=ws://push:1241
USER 65532:65532
STOPSIGNAL SIGTERM
ENTRYPOINT ["/app/app"]
