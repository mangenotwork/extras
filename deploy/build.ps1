<#
.SYNOPSIS
    Build all 21 extras images (Windows PowerShell 5.1 / 7).

.DESCRIPTION
    Build context is always the repository root (multi-module + replace ../../common).

.PARAMETER Tag
    Image tag, default 0.4.19.

.PARAMETER RegistryPrefix
    Optional image prefix, e.g. registry.example.com/team/. No registry, account or
    password is hard-coded: run "docker login" yourself, then pass the prefix here.

.PARAMETER Platform
    Optional --platform value, e.g. linux/amd64 or linux/arm64. Empty = docker default.

.PARAMETER Push
    Push the built images after a successful build.

.EXAMPLE
    powershell -ExecutionPolicy Bypass -File deploy\build.ps1
    powershell -ExecutionPolicy Bypass -File deploy\build.ps1 -Tag 0.5.0
    powershell -ExecutionPolicy Bypass -File deploy\build.ps1 -Tag 0.4.19 -RegistryPrefix registry.example.com/team/ -Push

.NOTES
    Kept ASCII-only on purpose: Windows PowerShell 5.1 reads BOM-less scripts as ANSI,
    which corrupts UTF-8 Chinese text and breaks parsing.
#>
param(
    [string]$Tag = "0.4.19",
    [string]$RegistryPrefix = "",
    [string]$Platform = "",
    [switch]$Push
)

$ErrorActionPreference = "Stop"

$Root = Split-Path -Parent (Split-Path -Parent $PSCommandPath)
Set-Location $Root

# name|Dockerfile (13 servers, then 8 clients/tools)
$Images = @(
    "blockword|apps/BlockWord/Dockerfile",
    "shortlink|apps/ShortLink/Dockerfile",
    "imghelper|apps/ImgHelper/Dockerfile",
    "wordhelper|apps/WordHelper/Dockerfile",
    "servicetable|apps/ServiceTable/Dockerfile",
    "im-conn|apps/IM-Conn/Dockerfile",
    "im-msg|apps/IM-Msg/Dockerfile",
    "im-user|apps/IM-User/Dockerfile",
    "logcentre|apps/LogCentre/Dockerfile",
    "gateway|apps/Gateway/Dockerfile",
    "minio-client|apps/MinioClient/Dockerfile",
    "proxy-helper|apps/ProxyHelper/Dockerfile",
    "push|apps/Push/Dockerfile",
    "grpcclient|apps/GrpcClient/Dockerfile",
    "pushclient-tcp|apps/PushClient/TcpClient/Dockerfile",
    "pushclient-udp|apps/PushClient/UdpClient/Dockerfile",
    "pushclient-ws|apps/PushClient/WSClient/Dockerfile",
    "im-test-tcp|apps/IM-Test/TCP/Dockerfile",
    "im-test-udp|apps/IM-Test/UDP/Dockerfile",
    "im-test-ws|apps/IM-Test/WS/Dockerfile",
    "servicetable-client|apps/ServiceTableClient/Dockerfile"
)

$Built = @()
$Index = 0
foreach ($entry in $Images) {
    $Index++
    $parts = $entry.Split("|")
    $name = $parts[0]
    $df = $parts[1]
    $image = "${RegistryPrefix}extras/${name}:${Tag}"

    $buildArgs = @("build", "-f", $df, "-t", $image)
    if ($Platform -ne "") { $buildArgs += @("--platform", $Platform) }
    $buildArgs += "."

    Write-Host "==> [$Index/$($Images.Count)] docker $($buildArgs -join ' ')" -ForegroundColor Cyan
    & docker @buildArgs
    if ($LASTEXITCODE -ne 0) {
        throw "docker build failed: $df"
    }
    $Built += $image
}

Write-Host ""
Write-Host "built $($Built.Count) images:" -ForegroundColor Green
foreach ($image in $Built) { Write-Host "  - $image" }

if ($Push) {
    Write-Host ""
    Write-Host "pushing images (make sure you ran docker login first)" -ForegroundColor Yellow
    foreach ($image in $Built) {
        & docker push $image
        if ($LASTEXITCODE -ne 0) { throw "docker push failed: $image" }
    }
}
