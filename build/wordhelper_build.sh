#! /usr/bin/env bash
# ---------------------------------------------------------------------------
# wordhelper 镜像构建（Dockerfile 在 apps/WordHelper/Dockerfile，构建上下文=仓库根）
#
# wordhelper 是仓库里唯一需要 CGO 的服务（gosseract/gojieba），Dockerfile 里
# builder 用 golang:1.25-bookworm 并安装 g++/libtesseract-dev/libleptonica-dev，
# 最终镜像 debian:bookworm-slim（tesseract + LibreOffice），体积必然偏大。
# 旧脚本在 app 目录 go mod vendor + go build 并硬编码 registry 凭据，已全部移除。
#
# 用法：
#   ./build/wordhelper_build.sh             # 默认 TAG=0.4.19
#   ./build/wordhelper_build.sh 0.5.0
#   REGISTRY_PREFIX=registry.example.com/team/ ./build/wordhelper_build.sh
# ---------------------------------------------------------------------------
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TAG="${1:-${TAG:-0.4.19}}"
PREFIX="${REGISTRY_PREFIX:-}"
IMAGE="${PREFIX}extras/wordhelper:${TAG}"

cd "$ROOT"
docker build -f apps/WordHelper/Dockerfile -t "$IMAGE" .
echo "built: $IMAGE"
