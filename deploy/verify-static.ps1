<#
.SYNOPSIS
    Static verification for the extras Docker deployment (Windows PowerShell 5.1 / 7).

.DESCRIPTION
    There is no Docker on the build host, so this script performs static checks:
      1. every apps/**/main.go directory has a Dockerfile and all 21 expected ones exist;
      2. every non --from COPY source path in each Dockerfile exists in the repo;
      3. the final stage USER is non-root (scratch stages use 65532:65532);
      4. WordHelper final stage cleans apt lists and uses --no-install-recommends;
      5. LogCentre / ServiceTable use alpine:3.20 with chown 65532 (writable /app);
      6. go.mod copies happen before "go mod download" (the replace ../../common trap);
      7. EXPOSE ports equal the prod ports in deploy/configs/<app>/app.yaml;
      8. deploy/build.sh and deploy/build.ps1 cover all 21 images;
      9. every ./configs/**/app.yaml referenced by compose exists, compose covers 21 images;
     10. .dockerignore exists and does not exclude apps/ or common/;
     11. .gitignore does not ignore go.sum.

    Exit code: 0 when all checks pass, 1 otherwise.

.NOTES
    Kept ASCII-only on purpose: Windows PowerShell 5.1 reads BOM-less scripts as ANSI,
    which corrupts UTF-8 Chinese text and breaks parsing.
#>

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent (Split-Path -Parent $PSCommandPath)
Set-Location $Root

$script:Failures = @()
$script:Checks = 0
function Pass([string]$msg) { $script:Checks++; Write-Host "[PASS] $msg" -ForegroundColor Green }
function Fail([string]$msg) { $script:Checks++; Write-Host "[FAIL] $msg" -ForegroundColor Red; $script:Failures += $msg }
function Check([bool]$cond, [string]$msg) { if ($cond) { Pass $msg } else { Fail $msg } }

# ---------------------------------------------------------------- expectations
# image name -> Dockerfile path (13 servers + 8 clients)
$Images = [ordered]@{
    "blockword"           = "apps/BlockWord/Dockerfile"
    "shortlink"           = "apps/ShortLink/Dockerfile"
    "imghelper"           = "apps/ImgHelper/Dockerfile"
    "wordhelper"          = "apps/WordHelper/Dockerfile"
    "servicetable"        = "apps/ServiceTable/Dockerfile"
    "im-conn"             = "apps/IM-Conn/Dockerfile"
    "im-msg"              = "apps/IM-Msg/Dockerfile"
    "im-user"             = "apps/IM-User/Dockerfile"
    "logcentre"           = "apps/LogCentre/Dockerfile"
    "gateway"             = "apps/Gateway/Dockerfile"
    "minio-client"        = "apps/MinioClient/Dockerfile"
    "proxy-helper"        = "apps/ProxyHelper/Dockerfile"
    "push"                = "apps/Push/Dockerfile"
    "grpcclient"          = "apps/GrpcClient/Dockerfile"
    "pushclient-tcp"      = "apps/PushClient/TcpClient/Dockerfile"
    "pushclient-udp"      = "apps/PushClient/UdpClient/Dockerfile"
    "pushclient-ws"       = "apps/PushClient/WSClient/Dockerfile"
    "im-test-tcp"         = "apps/IM-Test/TCP/Dockerfile"
    "im-test-udp"         = "apps/IM-Test/UDP/Dockerfile"
    "im-test-ws"          = "apps/IM-Test/WS/Dockerfile"
    "servicetable-client" = "apps/ServiceTableClient/Dockerfile"
}

# server Dockerfile -> deploy/configs directory (used by the EXPOSE check)
$ServiceConfigs = @{
    "apps/BlockWord/Dockerfile"    = "blockword"
    "apps/ShortLink/Dockerfile"    = "shortlink"
    "apps/ImgHelper/Dockerfile"    = "imghelper"
    "apps/WordHelper/Dockerfile"   = "wordhelper"
    "apps/ServiceTable/Dockerfile" = "servicetable"
    "apps/IM-Conn/Dockerfile"      = "im-conn"
    "apps/IM-Msg/Dockerfile"       = "im-msg"
    "apps/IM-User/Dockerfile"      = "im-user"
    "apps/LogCentre/Dockerfile"    = "logcentre"
    "apps/Gateway/Dockerfile"      = "gateway"
    "apps/MinioClient/Dockerfile"  = "minio-client"
    "apps/ProxyHelper/Dockerfile"  = "proxy-helper"
    "apps/Push/Dockerfile"         = "push"
}

Write-Host "=== extras Docker deployment static check ($Root) ===" -ForegroundColor Cyan

# ------------------------------------------------ 1. Dockerfile completeness
Write-Host ""
Write-Host "--- 1/11 Dockerfile completeness ---" -ForegroundColor Cyan
$mainDirs = @(Get-ChildItem -Path "apps" -Recurse -Filter "main.go" -File | ForEach-Object {
    $_.Directory.FullName.Substring($Root.Length + 1).Replace("\", "/")
})
foreach ($dir in $mainDirs) {
    Check (Test-Path (Join-Path $dir "Dockerfile")) "main.go dir has Dockerfile: $dir"
}
Check ($mainDirs.Count -eq 21) "apps has 21 main.go (actual $($mainDirs.Count))"
$missingDf = @()
foreach ($pair in $Images.GetEnumerator()) {
    if (-not (Test-Path $pair.Value)) { $missingDf += $pair.Value }
}
Check ($missingDf.Count -eq 0) "all 21 expected Dockerfiles exist $(if ($missingDf) { 'missing: ' + ($missingDf -join ',') })"
Check (@(Get-ChildItem -Path "apps" -Recurse -Filter "Dockerfile" -File).Count -ge 21) "apps has >= 21 Dockerfiles"

# ---------------------------------------------------- 2. Dockerfile parsing
function Get-DockerfileLines([string]$path) {
    @(Get-Content -Path $path -Encoding UTF8)
}

function Get-FinalStageImage([string[]]$lines) {
    $fromLines = @($lines | Where-Object { $_ -match '^\s*FROM\s+' })
    if ($fromLines.Count -eq 0) { return "" }
    $last = $fromLines[-1]
    $m = [regex]::Match($last, '^\s*FROM\s+([^\s]+)')
    if ($m.Success) { return $m.Groups[1].Value }
    return ""
}

function Get-FinalStageUser([string[]]$lines) {
    $lastFrom = -1
    for ($i = 0; $i -lt $lines.Count; $i++) {
        if ($lines[$i] -match '^\s*FROM\s+') { $lastFrom = $i }
    }
    $user = $null
    for ($i = $lastFrom + 1; $i -lt $lines.Count; $i++) {
        if ($lines[$i] -match '^\s*USER\s+(.+)$') { $user = $Matches[1].Trim() }
    }
    return $user
}

function Get-ServicePorts([string]$cfg) {
    # Only ports declared under httpServer/grpcServer/tcpServer/udpServer count.
    # logCentre also has a "prod:" field (UDP log port) and must not be compared.
    $section = ""
    $ports = @()
    foreach ($l in (Get-Content $cfg -Encoding UTF8)) {
        if ($l -match '^([A-Za-z][A-Za-z0-9]*):') { $section = $Matches[1]; continue }
        if ($l -match '^\s+prod:\s*(\d+)') {
            if (@("httpServer", "grpcServer", "tcpServer", "udpServer") -contains $section) {
                $ports += [int]$Matches[1]
            }
        }
    }
    return @($ports | Sort-Object -Unique)
}

function Get-ExposedPorts([string[]]$lines) {
    $ports = @()
    foreach ($line in $lines) {
        if ($line -match '^\s*EXPOSE\s+(.+)$') {
            foreach ($tok in ($Matches[1].Trim() -split '\s+')) {
                $num = ($tok -split '/')[0]
                if ($num -match '^\d+$') { $ports += [int]$num }
            }
        }
    }
    return $ports
}

Write-Host ""
Write-Host "--- 2/11 COPY source paths exist ---" -ForegroundColor Cyan
foreach ($pair in $Images.GetEnumerator()) {
    $df = $pair.Value
    if (-not (Test-Path $df)) { continue }
    $lines = Get-DockerfileLines $df
    $copyCount = 0
    foreach ($line in $lines) {
        $trim = $line.Trim()
        if ($trim -notmatch '^COPY\s+') { continue }
        if ($trim -match '^COPY\s+--from=') { continue }
        $copyCount++
        $tokens = @($trim -split '\s+')
        for ($i = 1; $i -lt $tokens.Count - 1; $i++) {
            $tok = $tokens[$i]
            if ($tok.StartsWith("--")) { continue }
            $rel = $tok
            if ($rel.StartsWith("./")) { $rel = $rel.Substring(2) }
            $leaf = Split-Path -Leaf $rel
            $exists = (Test-Path -Path $rel) -or (@(Get-Item -Path $rel -ErrorAction SilentlyContinue).Count -gt 0) -or ($leaf.Contains("*"))
            Check $exists "COPY source exists: $df -> $tok"
        }
    }
    Check ($copyCount -gt 0) "Dockerfile has at least one COPY: $df"
}

Write-Host ""
Write-Host "--- 3/11 final stage USER is non-root ---" -ForegroundColor Cyan
foreach ($pair in $Images.GetEnumerator()) {
    $df = $pair.Value
    if (-not (Test-Path $df)) { continue }
    $lines = Get-DockerfileLines $df
    $finalImage = Get-FinalStageImage $lines
    $user = Get-FinalStageUser $lines
    Check (($null -ne $user) -and ($user -ne "")) "final stage declares USER: $df"
    Check ($user -notin @("root", "0", "root:root", "0:0")) "final stage USER not root: $df (USER=$user)"
    if ($finalImage -eq "scratch") {
        Check ($user -eq "65532:65532") "scratch image USER=65532:65532: $df"
    }
}

Write-Host ""
Write-Host "--- 4/11 WordHelper final stage ---" -ForegroundColor Cyan
$whPath = "apps/WordHelper/Dockerfile"
if (Test-Path $whPath) {
    $wh = Get-DockerfileLines $whPath
    $whText = $wh -join "`n"
    Check ((Get-FinalStageImage $wh) -eq "debian:bookworm-slim") "WordHelper final stage is debian:bookworm-slim (actual $(Get-FinalStageImage $wh))"
    Check ($whText -match 'rm -rf /var/lib/apt/lists') "WordHelper removes apt lists"
    Check ($whText -match '--no-install-recommends') "WordHelper uses --no-install-recommends"
    Check ($whText -match 'CGO_ENABLED=1') "WordHelper builder uses CGO_ENABLED=1"
    Check ($whText -match 'libtesseract-dev') "WordHelper builder installs libtesseract-dev"
    Check ($whText -match 'libleptonica-dev') "WordHelper builder installs libleptonica-dev"
    Check ($whText -match 'tesseract-ocr-chi-sim') "WordHelper installs chi_sim language data"
    Check ($whText -match 'libreoffice-writer-nogui') "WordHelper uses libreoffice-writer-nogui"
    Check ($whText -match 'HOME=/app/temp') "WordHelper sets HOME=/app/temp"
}

Write-Host ""
Write-Host "--- 5/11 writable-dir services (LogCentre / ServiceTable) ---" -ForegroundColor Cyan
foreach ($df in @("apps/LogCentre/Dockerfile", "apps/ServiceTable/Dockerfile")) {
    if (-not (Test-Path $df)) { Fail "missing $df"; continue }
    $lines = Get-DockerfileLines $df
    $text = $lines -join "`n"
    $final = Get-FinalStageImage $lines
    Check ($final -eq "alpine:3.20") "$df final stage is alpine:3.20 (actual $final)"
    Check ($text -match 'chown') "$df chowns writable dirs"
    Check ($text -match '65532') "$df uses uid 65532"
    Check ($text -match 'USER 65532:65532') "$df final USER is 65532:65532"
}

Write-Host ""
Write-Host "--- 6/11 go.mod copy order (replace ../../common trap) ---" -ForegroundColor Cyan
foreach ($pair in $Images.GetEnumerator()) {
    $df = $pair.Value
    if (-not (Test-Path $df)) { continue }
    $lines = Get-DockerfileLines $df
    $dfDir = (Split-Path -Parent $df).Replace("\", "/")
    $gomod = Join-Path $dfDir "go.mod"
    $downloadIdx = -1
    for ($i = 0; $i -lt $lines.Count; $i++) {
        if ($lines[$i] -match '^RUN .*go mod download') { $downloadIdx = $i }
    }
    $hasDownload = $downloadIdx -ge 0
    $hasReplace = $false
    if (Test-Path $gomod) {
        $hasReplace = ((Get-Content $gomod -Raw -Encoding UTF8) -match 'replace github\.com/mangenotwork/extras/common')
    }
    if ($hasDownload) {
        $appModIdx = -1
        $commonModIdx = -1
        for ($i = 0; $i -lt $downloadIdx; $i++) {
            if ($lines[$i] -match ("^COPY " + [regex]::Escape($dfDir) + "/go\.mod")) { $appModIdx = $i }
            if ($lines[$i] -match '^COPY common/go\.mod') { $commonModIdx = $i }
        }
        Check ($appModIdx -ge 0) "$df copies app go.mod before go mod download"
        if ($hasReplace) {
            Check ($commonModIdx -ge 0) "$df copies common/go.mod before go mod download"
        }
    } else {
        Check (-not $hasReplace) "$df has no go mod download but also no common replace (replace=$hasReplace)"
    }
}

Write-Host ""
Write-Host "--- 7/11 EXPOSE equals deploy/configs prod ports ---" -ForegroundColor Cyan
foreach ($df in $ServiceConfigs.Keys) {
    if (-not (Test-Path $df)) { Fail "missing $df"; continue }
    $cfgName = $ServiceConfigs[$df]
    $cfg = "deploy/configs/$cfgName/app.yaml"
    if (-not (Test-Path $cfg)) { Fail "missing config $cfg"; continue }
    $expose = @(Get-ExposedPorts (Get-DockerfileLines $df) | Sort-Object -Unique)
    $prodPorts = @(Get-ServicePorts $cfg)
    Check (($expose -join ",") -eq ($prodPorts -join ",")) "EXPOSE matches $cfg : [$($expose -join ',')] vs [$($prodPorts -join ',')]"
}
foreach ($pair in $Images.GetEnumerator()) {
    if ($ServiceConfigs.ContainsKey($pair.Value)) { continue }
    if (-not (Test-Path $pair.Value)) { continue }
    $expose = @(Get-ExposedPorts (Get-DockerfileLines $pair.Value))
    Check ($expose.Count -eq 0) "client image exposes no port: $($pair.Value) (actual $($expose -join ','))"
}

Write-Host ""
Write-Host "--- 8/11 build scripts cover 21 images ---" -ForegroundColor Cyan
$expectedNames = @($Images.Keys)
$shNames = @(Select-String -Path "deploy/build.sh" -Pattern '^\s+"([a-z0-9-]+)\|\S+"' -AllMatches | ForEach-Object { $_.Matches[0].Groups[1].Value })
$psNames = @(Select-String -Path "deploy/build.ps1" -Pattern '^\s+"([a-z0-9-]+)\|\S+"' -AllMatches | ForEach-Object { $_.Matches[0].Groups[1].Value })
foreach ($n in $expectedNames) {
    Check ($shNames -contains $n) "deploy/build.sh covers $n"
    Check ($psNames -contains $n) "deploy/build.ps1 covers $n"
}
Check ($shNames.Count -eq 21) "deploy/build.sh entries = 21 (actual $($shNames.Count))"
Check ($psNames.Count -eq 21) "deploy/build.ps1 entries = 21 (actual $($psNames.Count))"

Write-Host ""
Write-Host "--- 9/11 compose checks ---" -ForegroundColor Cyan
$composePath = "deploy/docker-compose.yml"
if (-not (Test-Path $composePath)) {
    Fail "missing deploy/docker-compose.yml"
} else {
    $compose = Get-Content $composePath -Raw -Encoding UTF8
    $cfgRefs = @([regex]::Matches($compose, '\./configs/([A-Za-z0-9._-]+)/app\.yaml') | ForEach-Object { $_.Groups[1].Value } | Sort-Object -Unique)
    foreach ($ref in $cfgRefs) {
        Check (Test-Path "deploy/configs/$ref/app.yaml") "compose config exists: deploy/configs/$ref/app.yaml"
    }
    foreach ($name in @($ServiceConfigs.Values)) {
        Check ($cfgRefs -contains $name) "compose mounts service config: $name"
    }
    $composeImages = @([regex]::Matches($compose, 'image:\s*extras/([A-Za-z0-9._-]+):') | ForEach-Object { $_.Groups[1].Value } | Sort-Object -Unique)
    foreach ($n in $expectedNames) {
        Check ($composeImages -contains $n) "compose references image extras/$n"
    }
    Check (@([regex]::Matches($compose, 'profiles:')).Count -ge 8) "compose keeps clients in tools profile (>=8)"
    Check ($compose -match 'healthcheck') "compose defines healthchecks"
    Check ($compose -match 'condition: service_healthy') "compose waits for healthy deps"
    Check ($compose -match 'IM_USER_GRPC_ADDR: im-user:29128') "compose sets IM_USER_GRPC_ADDR for im-conn"
    $pushCfg = Get-Content "deploy/configs/push/app.yaml" -Raw -Encoding UTF8
    Check ($pushCfg -match 'mqType: nsq') "push config uses mqType nsq"
    Check ($pushCfg -match 'producer: nsqd:4150') "push config producer is nsqd:4150"
    Check ($pushCfg -match 'consumer: nsqlookupd:4161') "push config consumer is nsqlookupd:4161"
}

Write-Host ""
Write-Host "--- 10/11 .dockerignore ---" -ForegroundColor Cyan
if (-not (Test-Path ".dockerignore")) {
    Fail "missing .dockerignore"
} else {
    $di = @(Get-Content ".dockerignore" -Encoding UTF8)
    $bad = @($di | Where-Object { $_.Trim() -in @("apps", "apps/", "common", "common/", "apps/**", "common/**") })
    Check ($bad.Count -eq 0) ".dockerignore does not exclude apps/ or common/"
    $diText = $di -join "`n"
    Check ($diText -match '(?m)^\.git$') ".dockerignore excludes .git"
    Check ($diText -match '(?m)^build$') ".dockerignore excludes build/"
    Check ($diText -match '(?m)^deploy$') ".dockerignore excludes deploy/"
}

Write-Host ""
Write-Host "--- 11/11 go.sum is committable ---" -ForegroundColor Cyan
if (Test-Path ".gitignore") {
    $gi = Get-Content ".gitignore" -Raw -Encoding UTF8
    Check (-not ($gi -match '(?m)^go\.sum$')) ".gitignore does not ignore go.sum"
    Check (Test-Path "common/go.sum") "common/go.sum exists"
    $sumCount = @(Get-ChildItem -Path "apps" -Recurse -Filter "go.sum" -File).Count
    Check ($sumCount -ge 18) "apps has >= 18 go.sum files (actual $sumCount; 20 modules, 2 stdlib-only clients have none)"
}

# ---------------------------------------------------------------- summary
Write-Host ""
Write-Host "=== done: $script:Checks checks, $($script:Failures.Count) failures ===" -ForegroundColor Cyan
if ($script:Failures.Count -gt 0) {
    Write-Host "Failures:" -ForegroundColor Red
    foreach ($f in $script:Failures) { Write-Host "  - $f" -ForegroundColor Red }
    exit 1
}
Write-Host "ALL CHECKS PASSED" -ForegroundColor Green
exit 0
