# syntax=docker/dockerfile:1.7
#
# extras / im-test-tcp（IM TCP 客户端示例，不监听端口）
#
# 构建上下文必须是仓库根目录：
#   docker build -f apps/IM-Test/TCP/Dockerfile -t extras/im-test-tcp:0.4.19 .
#
# 该 module 在 apps/IM-Test/TCP，replace 指向 ../../../common。
# 连接地址通过 IM_TCP_ADDR 覆盖（默认 192.168.0.9:29123）。

FROM golang:1.25-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ENV CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH}
WORKDIR /src

COPY common/go.mod common/go.sum ./common/
COPY apps/IM-Test/TCP/go.mod apps/IM-Test/TCP/go.sum ./apps/IM-Test/TCP/
RUN cd apps/IM-Test/TCP && go mod download

COPY common/ ./common/
COPY apps/IM-Test/TCP/ ./apps/IM-Test/TCP/

WORKDIR /src/apps/IM-Test/TCP
RUN go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/app .

RUN apk add --no-cache ca-certificates tzdata

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

WORKDIR /app
COPY --from=builder /out/app /app/app

ENV TZ=Asia/Shanghai \
    IM_TCP_ADDR=im-conn:29123
USER 65532:65532
STOPSIGNAL SIGTERM
ENTRYPOINT ["/app/app"]
