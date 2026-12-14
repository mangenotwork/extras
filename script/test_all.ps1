# ---------------------------------------------------------------------------
# extras 单元测试 runner（Windows PowerShell）
#
# 说明：
#   * 仓库是"每个 app 一个 go.mod"的多模块结构，这个脚本逐个模块执行 go test；
#   * 测试不依赖 Redis/MySQL/MinIO/NSQ/MongoDB/etcd 等外部服务（依赖它们的路径
#     在测试里显式 t.Skip，或用进程内假实现替代）；
#   * apps/ServiceTableClient 是唯一没有 go.mod 的程序，用 GOPATH 模式（GO111MODULE=off）跑；
#   * WordHelper 的 gosseract/gojieba 需要 cgo，默认测试走 //go:build !cgo 桩实现。
#
# 用法：
#   powershell -ExecutionPolicy Bypass -File script\test_all.ps1
#   powershell -ExecutionPolicy Bypass -File script\test_all.ps1 -NoCover
# ---------------------------------------------------------------------------
param(
    [switch]$NoCover
)

$ErrorActionPreference = "Continue"

$Root = Split-Path -Parent (Split-Path -Parent $PSCommandPath)
Set-Location $Root

$env:CGO_ENABLED = "0"

$mods = @(Get-ChildItem -Recurse -Filter go.mod |
    Where-Object { $_.FullName -notmatch '\\vendor\\' } |
    ForEach-Object { $_.DirectoryName.Substring($Root.Length + 1) } |
    Sort-Object)

$flags = @("./...", "-count=1")
if (-not $NoCover) { $flags += "-cover" }

$fails = @()
$index = 0
foreach ($mod in $mods) {
    $index++
    Write-Host "==> [$index/$($mods.Count)] $mod" -ForegroundColor Cyan
    Push-Location (Join-Path $Root $mod)
    & go test @flags
    if ($LASTEXITCODE -ne 0) { $fails += $mod }
    Pop-Location
}

# 没有 go.mod 的纯标准库客户端：GOPATH 模式
$stc = "apps/ServiceTableClient"
if (Test-Path (Join-Path $Root $stc)) {
    Write-Host "==> [GOPATH] $stc" -ForegroundColor Cyan
    Push-Location (Join-Path $Root $stc)
    $env:GO111MODULE = "off"
    & go test @flags
    $stcCode = $LASTEXITCODE
    Remove-Item Env:GO111MODULE
    Pop-Location
    if ($stcCode -ne 0) { $fails += $stc }
}

Write-Host ""
if ($fails.Count -eq 0) {
    Write-Host "ALL TESTS PASSED ($($mods.Count + 1) modules)" -ForegroundColor Green
    exit 0
} else {
    Write-Host "FAILED MODULES: $($fails.Count)" -ForegroundColor Red
    $fails | ForEach-Object { Write-Host "  - $_" -ForegroundColor Red }
    exit 1
}
