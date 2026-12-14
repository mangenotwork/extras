# syntax=docker/dockerfile:1.7
#
# extras / minio-client（HTTP 8282，依赖 minio 对象存储）
#
# 构建上下文必须是仓库根目录：
#   docker build -f apps/MinioClient/Dockerfile -t extras/minio-client:0.4.19 .

FROM golang:1.25-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ENV CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH}
WORKDIR /src

COPY common/go.mod common/go.sum ./common/
COPY apps/MinioClient/go.mod apps/MinioClient/go.sum ./apps/MinioClient/
RUN cd apps/MinioClient && go mod download

COPY common/ ./common/
COPY apps/MinioClient/ ./apps/MinioClient/

WORKDIR /src/apps/MinioClient
RUN go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/app .

RUN apk add --no-cache ca-certificates tzdata

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

WORKDIR /app
COPY --from=builder /out/app /app/app
COPY --chown=65532:65532 apps/MinioClient/configs /app/configs

ENV TZ=Asia/Shanghai
USER 65532:65532
STOPSIGNAL SIGTERM
EXPOSE 8282
ENTRYPOINT ["/app/app"]
