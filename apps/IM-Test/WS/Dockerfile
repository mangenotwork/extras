# syntax=docker/dockerfile:1.7
#
# extras / im-test-ws（IM WebSocket 客户端示例，不监听端口）
#
# 构建上下文必须是仓库根目录：
#   docker build -f apps/IM-Test/WS/Dockerfile -t extras/im-test-ws:0.4.19 .
#
# 该 module 在 apps/IM-Test/WS，replace 指向 ../../../common。
# 登录接口通过 IM_LOGIN_URL 覆盖，WS 地址通过 IM_WS_URL 覆盖。

FROM golang:1.25-alpine AS builder
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ENV CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH}
WORKDIR /src

COPY common/go.mod common/go.sum ./common/
COPY apps/IM-Test/WS/go.mod apps/IM-Test/WS/go.sum ./apps/IM-Test/WS/
RUN cd apps/IM-Test/WS && go mod download

COPY common/ ./common/
COPY apps/IM-Test/WS/ ./apps/IM-Test/WS/

WORKDIR /src/apps/IM-Test/WS
RUN go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/app .

RUN apk add --no-cache ca-certificates tzdata

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo

WORKDIR /app
COPY --from=builder /out/app /app/app

ENV TZ=Asia/Shanghai \
    IM_LOGIN_URL=http://im-user:29127/login \
    IM_WS_URL=ws://im-conn:29121
USER 65532:65532
STOPSIGNAL SIGTERM
ENTRYPOINT ["/app/app"]
