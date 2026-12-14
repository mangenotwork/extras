# syntax=docker/dockerfile:1.7
#
# extras / im-test-udp（IM UDP 客户端示例，不监听端口）
#
# 构建上下文必须是仓库根目录：
#   docker build -f apps/IM-Test/UDP/Dockerfile -t extras/im-test-udp:0.4.19 .
#
# 该 module 在 apps/IM-Test/UDP，replace 指向 ../../../common。
# 目标地址通过 IM_UDP_HOST / IM_UDP_PORT 覆盖（默认 192.168.0.9:29124）。

FROM golang:1.25-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ENV CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH}
WORKDIR /src

COPY common/go.mod common/go.sum ./common/
COPY apps/IM-Test/UDP/go.mod apps/IM-Test/UDP/go.sum ./apps/IM-Test/UDP/
RUN cd apps/IM-Test/UDP && go mod download

COPY common/ ./common/
COPY apps/IM-Test/UDP/ ./apps/IM-Test/UDP/

WORKDIR /src/apps/IM-Test/UDP
RUN go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/app .

RUN apk add --no-cache ca-certificates tzdata

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

WORKDIR /app
COPY --from=builder /out/app /app/app

ENV TZ=Asia/Shanghai \
    IM_UDP_HOST=im-conn \
    IM_UDP_PORT=29124
USER 65532:65532
STOPSIGNAL SIGTERM
ENTRYPOINT ["/app/app"]
