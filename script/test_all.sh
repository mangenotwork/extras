#!/usr/bin/env bash
# ---------------------------------------------------------------------------
# extras 单元测试 runner（Linux / macOS / WSL / Git Bash）
#
# 说明：
#   * 多模块结构，逐个 go.mod 执行 go test；
#   * 测试不依赖 Redis/MySQL/MinIO/NSQ/MongoDB/etcd 等外部服务（依赖它们的路径
#     在测试里显式 t.Skip，或用进程内假实现替代）；
#   * apps/ServiceTableClient 没有 go.mod，需要 GOPATH 模式；标准 GOPATH 布局
#     （$GOPATH/src/github.com/mangenotwork/extras）下才能这样跑。
#
# 用法：
#   ./script/test_all.sh
#   NO_COVER=1 ./script/test_all.sh
# ---------------------------------------------------------------------------
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

export CGO_ENABLED=0

FLAGS=(./... -count=1)
if [[ -z "${NO_COVER:-}" ]]; then
  FLAGS+=(-cover)
fi

FAILS=0
MODS=$(find . -name go.mod -not -path './.git/*' -not -path './vendor/*' -print | sort)
for mod in $MODS; do
  dir="$(dirname "$mod")"
  echo "==> $dir"
  if ! (cd "$dir" && go test "${FLAGS[@]}"); then
    FAILS=$((FAILS + 1))
    echo "FAILED: $dir"
  fi
done

if [[ -d "$ROOT/apps/ServiceTableClient" ]]; then
  echo "==> apps/ServiceTableClient (GOPATH mode)"
  if ! (cd "$ROOT/apps/ServiceTableClient" && GO111MODULE=off go test "${FLAGS[@]}"); then
    FAILS=$((FAILS + 1))
  fi
fi

echo
if [[ $FAILS -eq 0 ]]; then
  echo "ALL TESTS PASSED"
else
  echo "FAILED MODULES: $FAILS"
  exit 1
fi
