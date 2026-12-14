# syntax=docker/dockerfile:1.7
#
# extras / pushclient-tcp（Push TCP 客户端示例，不监听端口）
#
# 构建上下文必须是仓库根目录：
#   docker build -f apps/PushClient/TcpClient/Dockerfile -t extras/pushclient-tcp:0.4.19 .
#
# 该 module 没有 require（纯标准库），因此不需要 common/，也不需要 go.sum。
# 连接地址通过 PUSH_TCP_ADDR 覆盖（默认 192.168.0.9:1243）。

FROM golang:1.25-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ENV CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH}
WORKDIR /src/app

COPY apps/PushClient/TcpClient/go.mod ./
COPY apps/PushClient/TcpClient/ ./

RUN go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/app .

RUN apk add --no-cache ca-certificates tzdata

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

WORKDIR /app
COPY --from=builder /out/app /app/app

ENV TZ=Asia/Shanghai \
    PUSH_TCP_ADDR=push:1243
USER 65532:65532
STOPSIGNAL SIGTERM
ENTRYPOINT ["/app/app"]
