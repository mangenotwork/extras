# syntax=docker/dockerfile:1.7
#
# extras / push（HTTP 1241 / gRPC 1242 / TCP 1243 / UDP 1244；依赖 redis + nsq + mongo）
#
# 构建上下文必须是仓库根目录：
#   docker build -f apps/Push/Dockerfile -t extras/push:0.4.19 .

FROM golang:1.25-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ENV CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH}
WORKDIR /src

COPY common/go.mod common/go.sum ./common/
COPY apps/Push/go.mod apps/Push/go.sum ./apps/Push/
RUN cd apps/Push && go mod download

COPY common/ ./common/
COPY apps/Push/ ./apps/Push/

WORKDIR /src/apps/Push
RUN go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/app .

RUN apk add --no-cache ca-certificates tzdata

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

WORKDIR /app
COPY --from=builder /out/app /app/app
COPY --chown=65532:65532 apps/Push/configs /app/configs

ENV TZ=Asia/Shanghai
USER 65532:65532
STOPSIGNAL SIGTERM
EXPOSE 1241 1242 1243 1244
ENTRYPOINT ["/app/app"]
