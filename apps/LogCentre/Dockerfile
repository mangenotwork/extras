# syntax=docker/dockerfile:1.7
#
# extras / logcentre（HTTP 22222/tcp + UDP 22223/udp）
#
# 构建上下文必须是仓库根目录：
#   docker build -f apps/LogCentre/Dockerfile -t extras/logcentre:0.4.19 .
#
# 为什么最终阶段不用 scratch：
#   LogCentre 会写 ./logs/<name>-YYYYMMDD.log 与 ./data.db（boltDB），
#   scratch 里 /app 的属主是 root:root，65532 进程无法新建文件。
#   因此最终阶段用 alpine:3.20，镜像只比 scratch 大 8~10MB。
#
# 目录约定：二进制放在 /usr/local/bin/app（不占 /app），
#   WORKDIR=/app 且 /app 属主为 65532，compose 可把 named volume 挂在 /app，
#   这样 logs/ 与 data.db 都能持久化（首次挂载时 Docker 会把镜像内 /app 内容与属主复制进卷）。

FROM golang:1.25-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ENV CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH}
WORKDIR /src

COPY common/go.mod common/go.sum ./common/
COPY apps/LogCentre/go.mod apps/LogCentre/go.sum ./apps/LogCentre/
RUN cd apps/LogCentre && go mod download

COPY common/ ./common/
COPY apps/LogCentre/ ./apps/LogCentre/

WORKDIR /src/apps/LogCentre
RUN go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/app .

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -g 65532 -S extras \
 && adduser -S -u 65532 -G extras -h /app -s /sbin/nologin extras \
 && mkdir -p /app/logs \
 && chown -R 65532:65532 /app

WORKDIR /app
COPY --from=builder /out/app /usr/local/bin/app
COPY --chown=65532:65532 apps/LogCentre/configs /app/configs

ENV TZ=Asia/Shanghai
USER 65532:65532
STOPSIGNAL SIGTERM
EXPOSE 22222/tcp 22223/udp
ENTRYPOINT ["/usr/local/bin/app"]
