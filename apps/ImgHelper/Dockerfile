# syntax=docker/dockerfile:1.7
#
# extras / imghelper（HTTP 12361 + gRPC 12362，需自带字体 ttf/）
#
# 构建上下文必须是仓库根目录：
#   docker build -f apps/ImgHelper/Dockerfile -t extras/imghelper:0.4.19 .
#
# 字体路径：代码里用 os.Getwd() + conf.Arg.TTF 拼路径，因此容器以 /app 为
# 工作目录，字体放在 /app/ttf，配置里 ttf: /ttf/Alibaba-PuHuiTi-Heavy.ttf 即可命中。

FROM golang:1.25-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ENV CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH}
WORKDIR /src

COPY common/go.mod common/go.sum ./common/
COPY apps/ImgHelper/go.mod apps/ImgHelper/go.sum ./apps/ImgHelper/
RUN cd apps/ImgHelper && go mod download

COPY common/ ./common/
COPY apps/ImgHelper/ ./apps/ImgHelper/

WORKDIR /src/apps/ImgHelper
RUN go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/app .

RUN apk add --no-cache ca-certificates tzdata

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

WORKDIR /app
COPY --from=builder /out/app /app/app
COPY --chown=65532:65532 apps/ImgHelper/configs /app/configs
# 水印/文字转图依赖的字体（约 2MB）
COPY --chown=65532:65532 apps/ImgHelper/ttf /app/ttf

ENV TZ=Asia/Shanghai
USER 65532:65532
STOPSIGNAL SIGTERM
EXPOSE 12361 12362
ENTRYPOINT ["/app/app"]
