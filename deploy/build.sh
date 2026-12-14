#!/usr/bin/env bash
# ---------------------------------------------------------------------------
# extras 镜像批量构建脚本（Linux / macOS / WSL / Git Bash）
#
# 用法：
#   ./deploy/build.sh                          # 构建全部 21 个镜像，TAG=0.4.19
#   ./deploy/build.sh 0.5.0                    # 指定 TAG
#   ./deploy/build.sh 0.4.19 registry.example.com/team   # 指定镜像前缀
#   REGISTRY_PREFIX=registry.example.com/team TAG=0.4.19 ./deploy/build.sh
#
# 约定：
#   * 构建上下文永远是仓库根目录（多模块 + replace ../../common 决定）；
#   * 脚本里没有写死任何 registry / 账号 / 密码。需要推送时请先自行
#     `docker login <registry>`，再用 REGISTRY_PREFIX 指定前缀；
#   * TAG / 前缀通过参数或环境变量注入，方便 CI 复用。
# ---------------------------------------------------------------------------
set -euo pipefail

TAG="${1:-${TAG:-0.4.19}}"
PREFIX="${2:-${REGISTRY_PREFIX:-}}"

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

# 名称|Dockerfile（顺序：13 个服务端，8 个客户端/工具）
IMAGES=(
  "blockword|apps/BlockWord/Dockerfile"
  "shortlink|apps/ShortLink/Dockerfile"
  "imghelper|apps/ImgHelper/Dockerfile"
  "wordhelper|apps/WordHelper/Dockerfile"
  "servicetable|apps/ServiceTable/Dockerfile"
  "im-conn|apps/IM-Conn/Dockerfile"
  "im-msg|apps/IM-Msg/Dockerfile"
  "im-user|apps/IM-User/Dockerfile"
  "logcentre|apps/LogCentre/Dockerfile"
  "gateway|apps/Gateway/Dockerfile"
  "minio-client|apps/MinioClient/Dockerfile"
  "proxy-helper|apps/ProxyHelper/Dockerfile"
  "push|apps/Push/Dockerfile"
  "grpcclient|apps/GrpcClient/Dockerfile"
  "pushclient-tcp|apps/PushClient/TcpClient/Dockerfile"
  "pushclient-udp|apps/PushClient/UdpClient/Dockerfile"
  "pushclient-ws|apps/PushClient/WSClient/Dockerfile"
  "im-test-tcp|apps/IM-Test/TCP/Dockerfile"
  "im-test-udp|apps/IM-Test/UDP/Dockerfile"
  "im-test-ws|apps/IM-Test/WS/Dockerfile"
  "servicetable-client|apps/ServiceTableClient/Dockerfile"
)

BUILT=()
for entry in "${IMAGES[@]}"; do
  name="${entry%%|*}"
  df="${entry##*|}"
  image="${PREFIX}extras/${name}:${TAG}"
  echo "==> [${#BUILT[@]}+1/${#IMAGES[@]}] docker build -f ${df} -t ${image} ."
  docker build -f "${df}" -t "${image}" .
  BUILT+=("${image}")
done

echo
echo "构建完成，共 ${#BUILT[@]} 个镜像："
for image in "${BUILT[@]}"; do
  echo "  - ${image}"
done

if [[ -n "${PUSH:-}" ]]; then
  echo
  echo "PUSH=1，开始推送（请确认已 docker login ${PREFIX:-<registry>}）"
  for image in "${BUILT[@]}"; do
    docker push "${image}"
  done
fi
