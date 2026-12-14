# syntax=docker/dockerfile:1.7
#
# extras / grpcclient（命令行工具，不监听端口）
#
# 构建上下文必须是仓库根目录：
#   docker build -f apps/GrpcClient/Dockerfile -t extras/grpcclient:0.4.19 .
#
# 程序会 conf.InitConf() 读取 ./configs/app.yaml，所以镜像内自带 configs；
# 后端 gRPC 地址可用环境变量覆盖：
#   BLOCKWORD_GRPC_ADDR / WORDHELPER_GRPC_ADDR

FROM golang:1.25-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ENV CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH}
WORKDIR /src

COPY common/go.mod common/go.sum ./common/
COPY apps/GrpcClient/go.mod apps/GrpcClient/go.sum ./apps/GrpcClient/
RUN cd apps/GrpcClient && go mod download

COPY common/ ./common/
COPY apps/GrpcClient/ ./apps/GrpcClient/

WORKDIR /src/apps/GrpcClient
RUN go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/app .

RUN apk add --no-cache ca-certificates tzdata

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

WORKDIR /app
COPY --from=builder /out/app /app/app
COPY --chown=65532:65532 apps/GrpcClient/configs /app/configs

ENV TZ=Asia/Shanghai \
    BLOCKWORD_GRPC_ADDR=blockword:11232 \
    WORDHELPER_GRPC_ADDR=wordhelper:11252
USER 65532:65532
STOPSIGNAL SIGTERM
ENTRYPOINT ["/app/app"]
