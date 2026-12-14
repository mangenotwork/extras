# syntax=docker/dockerfile:1.7
#
# extras / im-msg（HTTP 29125 + gRPC 29126，依赖 mysql imtest/imtest2）
#
# 构建上下文必须是仓库根目录：
#   docker build -f apps/IM-Msg/Dockerfile -t extras/im-msg:0.4.19 .

FROM golang:1.25-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ENV CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH}
WORKDIR /src

COPY common/go.mod common/go.sum ./common/
COPY apps/IM-Msg/go.mod apps/IM-Msg/go.sum ./apps/IM-Msg/
RUN cd apps/IM-Msg && go mod download

COPY common/ ./common/
COPY apps/IM-Msg/ ./apps/IM-Msg/

WORKDIR /src/apps/IM-Msg
RUN go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/app .

RUN apk add --no-cache ca-certificates tzdata

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

WORKDIR /app
COPY --from=builder /out/app /app/app
COPY --chown=65532:65532 apps/IM-Msg/configs /app/configs

ENV TZ=Asia/Shanghai
USER 65532:65532
STOPSIGNAL SIGTERM
EXPOSE 29125 29126
ENTRYPOINT ["/app/app"]
