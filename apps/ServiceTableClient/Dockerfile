# syntax=docker/dockerfile:1.7
#
# extras / servicetable-client（ServiceTable 客户端示例，不监听端口）
#
# 构建上下文必须是仓库根目录：
#   docker build -f apps/ServiceTableClient/Dockerfile -t extras/servicetable-client:0.4.19 .
#
# 注意：apps/ServiceTableClient/ 在仓库里没有 go.mod（它只有一行 log.Println 的
# 纯标准库 main 包）。为了不在仓库里新增 go.mod（保持多模块结构不变），
# 这里在 builder 内部生成一个临时 module 再编译。

FROM golang:1.25-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ENV CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH}
WORKDIR /src/app

COPY apps/ServiceTableClient/ ./
RUN go mod init extras.local/servicetable-client \
 && go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/app .

RUN apk add --no-cache ca-certificates tzdata

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

WORKDIR /app
COPY --from=builder /out/app /app/app

ENV TZ=Asia/Shanghai
USER 65532:65532
STOPSIGNAL SIGTERM
ENTRYPOINT ["/app/app"]
