# syntax=docker/dockerfile:1.7
#
# extras / wordhelper（HTTP 11251 + gRPC 11252）
#
# 构建上下文必须是仓库根目录：
#   docker build -f apps/WordHelper/Dockerfile -t extras/wordhelper:0.4.19 .
#
# 特殊点（本仓库唯一需要 CGO 的服务）：
#   * service 包用 //go:build cgo 隔离了 gosseract（tesseract OCR）与 gojieba 的真实实现，
#     !cgo 下只有桩函数。因此 builder 必须 CGO_ENABLED=1，并安装 g++（gojieba 的 C++
#     源码）与 libtesseract-dev/libleptonica-dev。
#   * 运行时依赖 tesseract 语言包（chi_sim）与 LibreOffice（document → pdf/html/jpg 转换），
#     最终镜像用 debian:bookworm-slim，会比其它服务大很多（数百 MB），这是业务必需。
#   * 转换逻辑往 ./temp 写临时文件，LibreOffice 还需要可写的 HOME，因此
#     /app/temp 属主 65532，HOME=/app/temp。

FROM golang:1.25-bookworm AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ENV CGO_ENABLED=1 GOOS=${TARGETOS} GOARCH=${TARGETARCH}
WORKDIR /src

RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      gcc g++ pkg-config ca-certificates tzdata libtesseract-dev libleptonica-dev \
 && rm -rf /var/lib/apt/lists/*

# replace ../../common 目标必须先存在，再 go mod download
COPY common/go.mod common/go.sum ./common/
COPY apps/WordHelper/go.mod apps/WordHelper/go.sum ./apps/WordHelper/
RUN cd apps/WordHelper && go mod download

COPY common/ ./common/
COPY apps/WordHelper/ ./apps/WordHelper/

WORKDIR /src/apps/WordHelper
RUN go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/app .

FROM debian:bookworm-slim

# 运行依赖：OCR（tesseract + 中文语言包 + leptonica）、文档转换（LibreOffice 无界面三件套）、
# 中文字体、时区与 CA。安装后清理 apt 缓存，避免把这些垃圾留在镜像层。
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      ca-certificates tzdata \
      tesseract-ocr tesseract-ocr-chi-sim liblept5 libtesseract5 \
      libreoffice-writer-nogui libreoffice-calc-nogui libreoffice-impress-nogui \
      fonts-wqy-zenhei \
 && rm -rf /var/lib/apt/lists/* /tmp/* /var/tmp/*

# /app 工作目录：配置 + 可写的 temp（OCR/转换的中间文件、LibreOffice 的 HOME）
WORKDIR /app
COPY --from=builder /out/app /usr/local/bin/app
COPY --chown=65532:65532 apps/WordHelper/configs /app/configs
RUN mkdir -p /app/temp && chown -R 65532:65532 /app/temp /app/configs

ENV TZ=Asia/Shanghai \
    HOME=/app/temp
USER 65532:65532
STOPSIGNAL SIGTERM
EXPOSE 11251 11252
ENTRYPOINT ["/usr/local/bin/app"]
