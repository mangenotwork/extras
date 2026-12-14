#! /usr/bin/env bash
# ---------------------------------------------------------------------------
# imghelper 镜像构建（Dockerfile 在 apps/ImgHelper/Dockerfile，构建上下文=仓库根）
#
# 旧脚本在 app 目录 go mod vendor + go build 并硬编码 registry 凭据，已全部移除。
# 字体（apps/ImgHelper/ttf）由 Dockerfile 直接 COPY 进镜像。
#
# 用法：
#   ./build/imghelper_build.sh              # 默认 TAG=0.4.19
#   ./build/imghelper_build.sh 0.5.0
#   REGISTRY_PREFIX=registry.example.com/team/ ./build/imghelper_build.sh
# ---------------------------------------------------------------------------
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TAG="${1:-${TAG:-0.4.19}}"
PREFIX="${REGISTRY_PREFIX:-}"
IMAGE="${PREFIX}extras/imghelper:${TAG}"

cd "$ROOT"
docker build -f apps/ImgHelper/Dockerfile -t "$IMAGE" .
echo "built: $IMAGE"
