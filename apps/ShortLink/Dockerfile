# syntax=docker/dockerfile:1.7
#
# extras / shortlink（HTTP 12333 + gRPC 12334，依赖 redis）
#
# 构建上下文必须是仓库根目录：
#   docker build -f apps/ShortLink/Dockerfile -t extras/shortlink:0.4.19 .

FROM golang:1.25-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ENV CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH}
WORKDIR /src

# replace ../../common 目标必须先存在，再 go mod download
COPY common/go.mod common/go.sum ./common/
COPY apps/ShortLink/go.mod apps/ShortLink/go.sum ./apps/ShortLink/
RUN cd apps/ShortLink && go mod download

COPY common/ ./common/
COPY apps/ShortLink/ ./apps/ShortLink/

WORKDIR /src/apps/ShortLink
RUN go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/app .

RUN apk add --no-cache ca-certificates tzdata

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

WORKDIR /app
COPY --from=builder /out/app /app/app
COPY --chown=65532:65532 apps/ShortLink/configs /app/configs

ENV TZ=Asia/Shanghai
USER 65532:65532
STOPSIGNAL SIGTERM
EXPOSE 12333 12334
ENTRYPOINT ["/app/app"]
