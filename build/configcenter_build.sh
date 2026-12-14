#! /usr/bin/env bash
# ---------------------------------------------------------------------------
# servicetable 镜像构建（旧 ConfigCenter 已更名为 ServiceTable）
#
# Dockerfile 在 apps/ServiceTable/Dockerfile，构建上下文=仓库根。
# 旧脚本在 app 目录 go mod vendor + go build 并硬编码 registry 凭据，已全部移除。
#
# 用法：
#   ./build/configcenter_build.sh           # 默认 TAG=0.4.19，构建 extras/servicetable
#   ./build/configcenter_build.sh 0.5.0
#   REGISTRY_PREFIX=registry.example.com/team/ ./build/configcenter_build.sh
# ---------------------------------------------------------------------------
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TAG="${1:-${TAG:-0.4.19}}"
PREFIX="${REGISTRY_PREFIX:-}"
IMAGE="${PREFIX}extras/servicetable:${TAG}"

cd "$ROOT"
docker build -f apps/ServiceTable/Dockerfile -t "$IMAGE" .
echo "built: $IMAGE"
