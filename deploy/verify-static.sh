#!/usr/bin/env bash
# ---------------------------------------------------------------------------
# extras Docker deployment static check (Linux / macOS / WSL / Git Bash).
#
# Mirrors deploy/verify-static.ps1. There is no Docker on the build host, so
# everything here is static verification.
#
# usage: ./deploy/verify-static.sh
# exit:  0 all checks pass, 1 otherwise
# ---------------------------------------------------------------------------
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

CHECKS=0
FAILURES=0
pass() { CHECKS=$((CHECKS+1)); echo "[PASS] $*"; }
fail() { CHECKS=$((CHECKS+1)); FAILURES=$((FAILURES+1)); echo "[FAIL] $*"; }
check() { if [ "$1" -eq 0 ]; then pass "$2"; else fail "$2"; fi; }

# image|dockerfile (13 servers + 8 clients)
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

# server dockerfile|config dir
SERVICE_CONFIGS=(
  "apps/BlockWord/Dockerfile|blockword"
  "apps/ShortLink/Dockerfile|shortlink"
  "apps/ImgHelper/Dockerfile|imghelper"
  "apps/WordHelper/Dockerfile|wordhelper"
  "apps/ServiceTable/Dockerfile|servicetable"
  "apps/IM-Conn/Dockerfile|im-conn"
  "apps/IM-Msg/Dockerfile|im-msg"
  "apps/IM-User/Dockerfile|im-user"
  "apps/LogCentre/Dockerfile|logcentre"
  "apps/Gateway/Dockerfile|gateway"
  "apps/MinioClient/Dockerfile|minio-client"
  "apps/ProxyHelper/Dockerfile|proxy-helper"
  "apps/Push/Dockerfile|push"
)

echo "=== extras Docker deployment static check ($ROOT) ==="

echo
echo "--- 1/11 Dockerfile completeness ---"
main_count=0
while IFS= read -r mainfile; do
  main_count=$((main_count+1))
  dir="$(dirname "$mainfile")"
  [ -f "$dir/Dockerfile" ]; check $? "main.go dir has Dockerfile: $dir"
done < <(find apps -name main.go -type f | sort)
[ "$main_count" -eq 21 ]; check $? "apps has 21 main.go (actual $main_count)"
missing=0
for entry in "${IMAGES[@]}"; do
  df="${entry##*|}"
  [ -f "$df" ] || { missing=$((missing+1)); echo "  missing Dockerfile: $df"; }
done
[ "$missing" -eq 0 ]; check $? "all 21 expected Dockerfiles exist"

echo
echo "--- 2/11 COPY source paths exist ---"
for entry in "${IMAGES[@]}"; do
  df="${entry##*|}"
  [ -f "$df" ] || continue
  copy_count=0
  while IFS= read -r line; do
    trim="$(echo "$line" | sed 's/^[[:space:]]*//')"
    case "$trim" in
      "COPY --from="*) continue ;;
      COPY*) ;;
      *) continue ;;
    esac
    copy_count=$((copy_count+1))
    rest="${trim#COPY }"
    srcs=""
    for tok in $rest; do
      case "$tok" in
        --*) continue ;;
        *) srcs="$srcs $tok" ;;
      esac
    done
    # last token is destination
    set -- $srcs
    n=$#
    i=1
    while [ "$i" -lt "$n" ]; do
      src="${!i}"
      rel="${src#./}"
      if [ -e "$rel" ] || ls -d "$rel" >/dev/null 2>&1; then
        pass "COPY source exists: $df -> $src"
      else
        fail "COPY source exists: $df -> $src"
      fi
      i=$((i+1))
    done
  done <<< "$(grep -E '^\s*COPY\s' "$df")"
  [ "$copy_count" -gt 0 ]; check $? "Dockerfile has at least one COPY: $df"
done

echo
echo "--- 3/11 final stage USER is non-root ---"
for entry in "${IMAGES[@]}"; do
  df="${entry##*|}"
  [ -f "$df" ] || continue
  final_image="$(grep -E '^\s*FROM\s' "$df" | tail -n 1 | sed -E 's/^\s*FROM\s+([^[:space:]]+).*/\1/')"
  user="$(grep -E '^\s*USER\s' "$df" | tail -n 1 | sed -E 's/^\s*USER\s+//' | tr -d '\r')"
  if [ -n "$user" ]; then pass "final stage declares USER: $df ($user)"; else fail "final stage declares USER: $df"; fi
  case "$user" in
    root|0|root:root|0:0|"") fail "final stage USER not root: $df (USER=$user)" ;;
    *) pass "final stage USER not root: $df (USER=$user)" ;;
  esac
  if [ "$final_image" = "scratch" ]; then
    [ "$user" = "65532:65532" ]; check $? "scratch image USER=65532:65532: $df"
  fi
done

echo
echo "--- 4/11 WordHelper final stage ---"
wh="apps/WordHelper/Dockerfile"
if [ -f "$wh" ]; then
  final_image="$(grep -E '^\s*FROM\s' "$wh" | tail -n 1 | sed -E 's/^\s*FROM\s+([^[:space:]]+).*/\1/')"
  [ "$final_image" = "debian:bookworm-slim" ]; check $? "WordHelper final stage is debian:bookworm-slim (actual $final_image)"
  grep -q 'rm -rf /var/lib/apt/lists' "$wh"; check $? "WordHelper removes apt lists"
  grep -q -- '--no-install-recommends' "$wh"; check $? "WordHelper uses --no-install-recommends"
  grep -q 'CGO_ENABLED=1' "$wh"; check $? "WordHelper builder uses CGO_ENABLED=1"
  grep -q 'libtesseract-dev' "$wh"; check $? "WordHelper builder installs libtesseract-dev"
  grep -q 'libleptonica-dev' "$wh"; check $? "WordHelper builder installs libleptonica-dev"
  grep -q 'tesseract-ocr-chi-sim' "$wh"; check $? "WordHelper installs chi_sim language data"
  grep -q 'libreoffice-writer-nogui' "$wh"; check $? "WordHelper uses libreoffice-writer-nogui"
  grep -q 'HOME=/app/temp' "$wh"; check $? "WordHelper sets HOME=/app/temp"
fi

echo
echo "--- 5/11 writable-dir services (LogCentre / ServiceTable) ---"
for df in apps/LogCentre/Dockerfile apps/ServiceTable/Dockerfile; do
  if [ ! -f "$df" ]; then fail "missing $df"; continue; fi
  final_image="$(grep -E '^\s*FROM\s' "$df" | tail -n 1 | sed -E 's/^\s*FROM\s+([^[:space:]]+).*/\1/')"
  [ "$final_image" = "alpine:3.20" ]; check $? "$df final stage is alpine:3.20 (actual $final_image)"
  grep -q 'chown' "$df"; check $? "$df chowns writable dirs"
  grep -q '65532' "$df"; check $? "$df uses uid 65532"
  grep -q 'USER 65532:65532' "$df"; check $? "$df final USER is 65532:65532"
done

echo
echo "--- 6/11 go.mod copy order (replace ../../common trap) ---"
for entry in "${IMAGES[@]}"; do
  df="${entry##*|}"
  [ -f "$df" ] || continue
  dir="$(dirname "$df")"
  gomod="$dir/go.mod"
  has_replace=1
  [ -f "$gomod" ] && grep -q 'replace github.com/mangenotwork/extras/common' "$gomod" && has_replace=0
  download_line="$(grep -n -E '^RUN .*go mod download' "$df" | head -n 1 | cut -d: -f1)"
  if [ -n "$download_line" ]; then
    app_mod_line="$(grep -n -E "^COPY (.*/)?${dir}/go\.mod" "$df" | head -n 1 | cut -d: -f1)"
    [ -n "$app_mod_line" ] && [ "$app_mod_line" -lt "$download_line" ]
    check $? "$df copies app go.mod before go mod download"
    if [ "$has_replace" -eq 0 ]; then
      common_mod_line="$(grep -n '^COPY common/go.mod' "$df" | head -n 1 | cut -d: -f1)"
      [ -n "$common_mod_line" ] && [ "$common_mod_line" -lt "$download_line" ]
      check $? "$df copies common/go.mod before go mod download"
    fi
  else
    [ "$has_replace" -eq 1 ]; check $? "$df has no go mod download and no common replace"
  fi
done

echo
echo "--- 7/11 EXPOSE equals deploy/configs prod ports ---"
for entry in "${SERVICE_CONFIGS[@]}"; do
  df="${entry%%|*}"
  cfg="deploy/configs/${entry##*|}/app.yaml"
  [ -f "$df" ] || { fail "missing $df"; continue; }
  [ -f "$cfg" ] || { fail "missing config $cfg"; continue; }
  expose="$(grep -E '^\s*EXPOSE\s' "$df" | sed 's/EXPOSE//g' | tr ' ' '\n' | grep -E '^[0-9]+' | sed 's#/.*##' | sort -u | paste -sd ',' -)"
  # only ports under httpServer/grpcServer/tcpServer/udpServer; logCentre also has a
  # "prod:" (UDP log port) that must not be compared with EXPOSE
  prod="$(awk -F: '
    /^[A-Za-z][A-Za-z0-9]*:/ { sec=$1 }
    /^\s+prod:/ { if (sec=="httpServer" || sec=="grpcServer" || sec=="tcpServer" || sec=="udpServer") { gsub(/[^0-9]/,"",$2); print $2 } }
  ' "$cfg" | sort -u | paste -sd ',' -)"
  [ "$expose" = "$prod" ]; check $? "EXPOSE matches $cfg : [$expose] vs [$prod]"
done
for entry in "${IMAGES[@]}"; do
  df="${entry##*|}"
  is_server=1
  for sc in "${SERVICE_CONFIGS[@]}"; do
    [ "${sc%%|*}" = "$df" ] && is_server=0
  done
  [ "$is_server" -eq 1 ] || continue
  [ -f "$df" ] || continue
  expose="$(grep -E '^\s*EXPOSE\s' "$df" | wc -l | tr -d ' ')"
  [ "$expose" -eq 0 ]; check $? "client image exposes no port: $df"
done

echo
echo "--- 8/11 build scripts cover 21 images ---"
sh_names="$(grep -E '^\s+"[a-z0-9-]+\|\S+"' deploy/build.sh | sed -E 's/.*"([a-z0-9-]+)\|.*/\1/' | sort -u)"
ps_names="$(grep -E '^\s+"[a-z0-9-]+\|\S+"' deploy/build.ps1 | sed -E 's/.*"([a-z0-9-]+)\|.*/\1/' | sort -u)"
for entry in "${IMAGES[@]}"; do
  name="${entry%%|*}"
  echo "$sh_names" | grep -qx "$name"; check $? "deploy/build.sh covers $name"
  echo "$ps_names" | grep -qx "$name"; check $? "deploy/build.ps1 covers $name"
done
[ "$(echo "$sh_names" | wc -l | tr -d ' ')" -eq 21 ]; check $? "deploy/build.sh entries = 21"
[ "$(echo "$ps_names" | wc -l | tr -d ' ')" -eq 21 ]; check $? "deploy/build.ps1 entries = 21"

echo
echo "--- 9/11 compose checks ---"
compose="deploy/docker-compose.yml"
if [ ! -f "$compose" ]; then
  fail "missing deploy/docker-compose.yml"
else
  for ref in $(grep -oE '\./configs/[A-Za-z0-9._-]+/app\.yaml' "$compose" | sed -E 's#\./configs/([^/]+)/app\.yaml#\1#' | sort -u); do
    [ -f "deploy/configs/$ref/app.yaml" ]; check $? "compose config exists: deploy/configs/$ref/app.yaml"
  done
  for sc in "${SERVICE_CONFIGS[@]}"; do
    name="${sc##*|}"
    grep -q "configs/$name/app.yaml" "$compose"; check $? "compose mounts service config: $name"
  done
  for entry in "${IMAGES[@]}"; do
    name="${entry%%|*}"
    grep -q "extras/$name:" "$compose"; check $? "compose references image extras/$name"
  done
  [ "$(grep -c 'profiles:' "$compose")" -ge 8 ]; check $? "compose keeps clients in tools profile (>=8)"
  grep -q 'healthcheck' "$compose"; check $? "compose defines healthchecks"
  grep -q 'condition: service_healthy' "$compose"; check $? "compose waits for healthy deps"
  grep -q 'IM_USER_GRPC_ADDR: im-user:29128' "$compose"; check $? "compose sets IM_USER_GRPC_ADDR for im-conn"
  grep -q 'mqType: nsq' deploy/configs/push/app.yaml; check $? "push config uses mqType nsq"
  grep -q 'producer: nsqd:4150' deploy/configs/push/app.yaml; check $? "push config producer is nsqd:4150"
  grep -q 'consumer: nsqlookupd:4161' deploy/configs/push/app.yaml; check $? "push config consumer is nsqlookupd:4161"
fi

echo
echo "--- 10/11 .dockerignore ---"
if [ ! -f .dockerignore ]; then
  fail "missing .dockerignore"
else
  bad="$(grep -E '^(apps|apps/|common|common/|apps/\*\*|common/\*\*)$' .dockerignore | wc -l | tr -d ' ')"
  [ "$bad" -eq 0 ]; check $? ".dockerignore does not exclude apps/ or common/"
  grep -qx '\.git' .dockerignore; check $? ".dockerignore excludes .git"
  grep -qx 'build' .dockerignore; check $? ".dockerignore excludes build/"
  grep -qx 'deploy' .dockerignore; check $? ".dockerignore excludes deploy/"
fi

echo
echo "--- 11/11 go.sum is committable ---"
if [ -f .gitignore ]; then
  grep -qx 'go.sum' .gitignore; [ $? -ne 0 ]; check $? ".gitignore does not ignore go.sum"
  [ -f common/go.sum ]; check $? "common/go.sum exists"
  sum_count="$(find apps -name go.sum -type f | wc -l | tr -d ' ')"
  [ "$sum_count" -ge 18 ]; check $? "apps has >= 18 go.sum files (actual $sum_count)"
fi

echo
echo "=== done: $CHECKS checks, $FAILURES failures ==="
if [ "$FAILURES" -gt 0 ]; then
  echo "FAILED"
  exit 1
fi
echo "ALL CHECKS PASSED"
exit 0
