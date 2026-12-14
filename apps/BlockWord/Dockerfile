# syntax=docker/dockerfile:1.7
#
# extras / blockword（HTTP 11231 + gRPC 11232，依赖 redis）
#
# 构建上下文必须是仓库根目录：
#   docker build -f apps/BlockWord/Dockerfile -t extras/blockword:0.4.19 .
#
# 多模块说明：apps/BlockWord 是独立 module，它的 go.mod 里写着
#   replace github.com/mangenotwork/extras/common => ../../common
# 所以 go mod download 之前必须先把 common 与 app 两个 module 的
# go.mod/go.sum 都放进 builder，否则会报 replacement directory does not exist。

FROM golang:1.25-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ENV CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH}
WORKDIR /src

# 1) 依赖缓存层：两个 module 的 go.mod/go.sum 先就位
COPY common/go.mod common/go.sum ./common/
COPY apps/BlockWord/go.mod apps/BlockWord/go.sum ./apps/BlockWord/
RUN cd apps/BlockWord && go mod download

# 2) 源码（.dockerignore 已排除本地产物）
COPY common/ ./common/
COPY apps/BlockWord/ ./apps/BlockWord/

# 3) 纯 Go 静态二进制
WORKDIR /src/apps/BlockWord
RUN go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/app .

# 4) scratch 阶段需要的时区数据与 CA 证书
RUN apk add --no-cache ca-certificates tzdata

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

# /app 只读即可：blockword 不在工作目录写文件，日志直接输出到 stdout
WORKDIR /app
COPY --from=builder /out/app /app/app
COPY --chown=65532:65532 apps/BlockWord/configs /app/configs

ENV TZ=Asia/Shanghai
USER 65532:65532
STOPSIGNAL SIGTERM
EXPOSE 11231 11232
ENTRYPOINT ["/app/app"]
