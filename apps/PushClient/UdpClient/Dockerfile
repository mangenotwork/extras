# syntax=docker/dockerfile:1.7
#
# extras / pushclient-udp（Push UDP 客户端示例，不监听端口）
#
# 构建上下文必须是仓库根目录：
#   docker build -f apps/PushClient/UdpClient/Dockerfile -t extras/pushclient-udp:0.4.19 .
#
# 该 module 没有 require（纯标准库），因此不需要 common/，也不需要 go.sum。
#
# 注意：代码里 PUSH_UDP_HOST 会经过 net.ParseIP()，只能填 IP 字面量，不能填域名。
# 默认 127.0.0.1 仅保证程序能启动；在 compose 内使用需显式指定 push 容器的 IP，
# 或给 push 服务配置固定 IP / network alias 后再用 IP 地址。

FROM golang:1.25-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ENV CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH}
WORKDIR /src/app

COPY apps/PushClient/UdpClient/go.mod ./
COPY apps/PushClient/UdpClient/ ./

RUN go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/app .

RUN apk add --no-cache ca-certificates tzdata

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

WORKDIR /app
COPY --from=builder /out/app /app/app

ENV TZ=Asia/Shanghai \
    PUSH_UDP_HOST=127.0.0.1 \
    PUSH_UDP_PORT=1244
USER 65532:65532
STOPSIGNAL SIGTERM
ENTRYPOINT ["/app/app"]
