# syntax=docker/dockerfile:1.7
#
# extras / im-user（HTTP 29127 + gRPC 29128，依赖 mysql imtest/imtest2）
#
# 构建上下文必须是仓库根目录：
#   docker build -f apps/IM-User/Dockerfile -t extras/im-user:0.4.19 .

FROM golang:1.25-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ENV CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH}
WORKDIR /src

COPY common/go.mod common/go.sum ./common/
COPY apps/IM-User/go.mod apps/IM-User/go.sum ./apps/IM-User/
RUN cd apps/IM-User && go mod download

COPY common/ ./common/
COPY apps/IM-User/ ./apps/IM-User/

WORKDIR /src/apps/IM-User
RUN go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/app .

RUN apk add --no-cache ca-certificates tzdata

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

WORKDIR /app
COPY --from=builder /out/app /app/app
COPY --chown=65532:65532 apps/IM-User/configs /app/configs

ENV TZ=Asia/Shanghai
USER 65532:65532
STOPSIGNAL SIGTERM
EXPOSE 29127 29128
ENTRYPOINT ["/app/app"]
