# syntax=docker/dockerfile:1.7
#
# extras / im-conn（HTTP/WS 29121 / gRPC 29122 / TCP 29123 / UDP 29124）
#
# 构建上下文必须是仓库根目录：
#   docker build -f apps/IM-Conn/Dockerfile -t extras/im-conn:0.4.19 .
#
# IM-User 的 gRPC 地址由环境变量 IM_USER_GRPC_ADDR 覆盖（代码默认 192.168.0.9:29128），
# 这里给出 compose 网络内的默认值，运行时可再覆盖。

FROM golang:1.25-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ENV CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH}
WORKDIR /src

COPY common/go.mod common/go.sum ./common/
COPY apps/IM-Conn/go.mod apps/IM-Conn/go.sum ./apps/IM-Conn/
RUN cd apps/IM-Conn && go mod download

COPY common/ ./common/
COPY apps/IM-Conn/ ./apps/IM-Conn/

WORKDIR /src/apps/IM-Conn
RUN go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/app .

RUN apk add --no-cache ca-certificates tzdata

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

WORKDIR /app
COPY --from=builder /out/app /app/app
COPY --chown=65532:65532 apps/IM-Conn/configs /app/configs

ENV TZ=Asia/Shanghai \
    IM_USER_GRPC_ADDR=im-user:29128
USER 65532:65532
STOPSIGNAL SIGTERM
EXPOSE 29121 29122 29123 29124
ENTRYPOINT ["/app/app"]
