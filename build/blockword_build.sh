#! /usr/bin/env bash
# ---------------------------------------------------------------------------
# blockword 镜像构建（Dockerfile 在 apps/BlockWord/Dockerfile，构建上下文=仓库根）
#
# 旧脚本的问题：在 app 目录里 go mod vendor + go build 生成二进制再 COPY，
# 还硬编码了 registry 账号密码。新脚本只调用 Dockerfile（多阶段构建在容器内编译），
# 不产生本地产物、不依赖 vendor、不包含任何凭据。
#
# 用法：
#   ./build/blockword_build.sh              # 默认 TAG=0.4.19
#   ./build/blockword_build.sh 0.5.0        # 指定 TAG
#   REGISTRY_PREFIX=registry.example.com/team/ ./build/blockword_build.sh
# ---------------------------------------------------------------------------
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TAG="${1:-${TAG:-0.4.19}}"
PREFIX="${REGISTRY_PREFIX:-}"
IMAGE="${PREFIX}extras/blockword:${TAG}"

cd "$ROOT"
docker build -f apps/BlockWord/Dockerfile -t "$IMAGE" .
echo "built: $IMAGE"
