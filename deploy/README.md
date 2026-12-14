# extras Docker 部署指南

本目录（`deploy/`）提供 extras 项目 **21 个可执行程序** 的镜像构建与一键编排：

| 类别 | 数量 | 程序 |
| --- | --- | --- |
| 服务端 | 13 | BlockWord、ShortLink、ImgHelper、WordHelper、ServiceTable、IM-Conn、IM-Msg、IM-User、LogCentre、Gateway、MinioClient、ProxyHelper、Push |
| 客户端 / 工具 | 8 | GrpcClient、PushClient/{TcpClient,UdpClient,WSClient}、IM-Test/{TCP,UDP,WS}、ServiceTableClient |

每个程序的 Dockerfile 就在其源码目录（如 `apps/BlockWord/Dockerfile`），构建上下文**固定是仓库根目录**，原因是本仓库是多模块结构：

```
extras/                       <- docker build 上下文 = 仓库根
├── common/                   <- 独立 module（共享库）
├── apps/BlockWord/           <- 独立 module，go.mod 里 replace common => ../../common
│   ├── go.mod / go.sum
│   ├── configs/app.yaml
│   └── Dockerfile            <- 本目录
└── deploy/                   <- compose、运行时配置、构建脚本、静态校验
```

---

## 1. 前置条件

- Docker Engine 20.10+（默认启用 BuildKit；Dockerfile 使用多阶段构建与 `--chown`）。
- 构建机可以访问 Go 模块代理（默认走 `GOPROXY=https://proxy.golang.org,direct`；国内可设
  `GOPROXY=https://goproxy.cn,direct`）。构建阶段会 `go mod download`，所以**首次构建需要网络**。
- 目标架构默认跟随构建机（`TARGETARCH`，通常 amd64）；交叉构建用 `--platform`（见下文）。
- 本仓库开发机没有 Docker/WSL/gcc，因此仓库内提供的是**静态校验**脚本，没有真正执行过 `docker build`；
  详见第 9 节。

---

## 2. 镜像清单与端口

| 镜像 | Dockerfile | 端口 | 依赖 |
| --- | --- | --- | --- |
| `extras/blockword` | `apps/BlockWord/Dockerfile` | 11231/tcp（HTTP）、11232/tcp（gRPC） | redis |
| `extras/shortlink` | `apps/ShortLink/Dockerfile` | 12333/tcp、12334/tcp | redis |
| `extras/imghelper` | `apps/ImgHelper/Dockerfile` | 12361/tcp、12362/tcp | 自带 ttf 字体 |
| `extras/wordhelper` | `apps/WordHelper/Dockerfile` | 11251/tcp、11252/tcp | tesseract + LibreOffice |
| `extras/servicetable` | `apps/ServiceTable/Dockerfile` | 1281/tcp、1282/tcp | 本地 `log.data` |
| `extras/im-conn` | `apps/IM-Conn/Dockerfile` | 29121-29124（HTTP/WS、gRPC、TCP、UDP） | im-user gRPC |
| `extras/im-msg` | `apps/IM-Msg/Dockerfile` | 29125/tcp、29126/tcp | mysql（imtest、imtest2） |
| `extras/im-user` | `apps/IM-User/Dockerfile` | 29127/tcp、29128/tcp | mysql（imtest、imtest2） |
| `extras/logcentre` | `apps/LogCentre/Dockerfile` | 22222/tcp、22223/udp | 本地 `logs/`、`data.db` |
| `extras/gateway` | `apps/Gateway/Dockerfile` | 8181/tcp | — |
| `extras/minio-client` | `apps/MinioClient/Dockerfile` | 8282/tcp | minio |
| `extras/proxy-helper` | `apps/ProxyHelper/Dockerfile` | 8111/tcp | — |
| `extras/push` | `apps/Push/Dockerfile` | 1241-1244（HTTP/WS、gRPC、TCP、UDP） | redis + nsq + mongo |
| `extras/grpcclient` | `apps/GrpcClient/Dockerfile` | — | 自带 configs，env 覆盖后端地址 |
| `extras/pushclient-tcp` | `apps/PushClient/TcpClient/Dockerfile` | — | `PUSH_TCP_ADDR` |
| `extras/pushclient-udp` | `apps/PushClient/UdpClient/Dockerfile` | — | `PUSH_UDP_HOST`/`PUSH_UDP_PORT` |
| `extras/pushclient-ws` | `apps/PushClient/WSClient/Dockerfile` | — | `PUSH_WS_URL` |
| `extras/im-test-tcp` | `apps/IM-Test/TCP/Dockerfile` | — | `IM_TCP_ADDR` |
| `extras/im-test-udp` | `apps/IM-Test/UDP/Dockerfile` | — | `IM_UDP_HOST`/`IM_UDP_PORT` |
| `extras/im-test-ws` | `apps/IM-Test/WS/Dockerfile` | — | `IM_LOGIN_URL`/`IM_WS_URL` |
| `extras/servicetable-client` | `apps/ServiceTableClient/Dockerfile` | — | — |

所有镜像都满足：

- 多阶段构建，镜像内**没有编译器、源码、go 缓存、apt/apk 缓存**；
- 最终阶段 **USER 65532:65532**（非 root）；
- `STOPSIGNAL SIGTERM`、`ENV TZ=Asia/Shanghai`、`EXPOSE` 与 `deploy/configs/<app>/app.yaml` 中的 `prod` 完全一致；
- 应用日志走 stdout（`common/logger` 默认终端输出），收集由 LogCentre 负责；
- 配置注入方式：**镜像内自带 `apps/<App>/configs`，运行时用 `-v`/compose 挂载覆盖 `configs/app.yaml`**。

---

## 3. 构建

### 3.1 批量构建（推荐）

```bash
# Linux / macOS / WSL / Git Bash（脚本没有 exec 位时用 bash 前缀，或先 chmod +x）
bash deploy/build.sh                 # 全部 21 个镜像，TAG 默认 0.4.19
bash deploy/build.sh 0.5.0           # 指定 TAG
bash deploy/build.sh 0.4.19 registry.example.com/team/   # 指定镜像前缀（不写死任何 registry/账号）
PUSH=1 bash deploy/build.sh 0.4.19   # 构建后推送（先自行 docker login）
```

```powershell
# Windows PowerShell（仓库不含 BOM 的脚本在 PowerShell 5.1 下需要放宽执行策略）
powershell -ExecutionPolicy Bypass -File deploy\build.ps1
powershell -ExecutionPolicy Bypass -File deploy\build.ps1 -Tag 0.5.0
powershell -ExecutionPolicy Bypass -File deploy\build.ps1 -Tag 0.4.19 -RegistryPrefix registry.example.com/team/ -Push
powershell -ExecutionPolicy Bypass -File deploy\build.ps1 -Platform linux/arm64   # 交叉构建
```

两个脚本都维护同一份 21 条清单，且**不包含任何 registry 账号密码**；旧 `build/*.sh` 里的
`docker login ... --password=...`、`go mod vendor`、在 app 目录预编译二进制等流程已全部删除。

### 3.2 单镜像构建（手工）

构建上下文永远是仓库根 `.`，所以 `docker build -f <Dockerfile> -t <image> .`：

```bash
# 13 个服务端
docker build -f apps/BlockWord/Dockerfile      -t extras/blockword:0.4.19 .
docker build -f apps/ShortLink/Dockerfile      -t extras/shortlink:0.4.19 .
docker build -f apps/ImgHelper/Dockerfile      -t extras/imghelper:0.4.19 .
docker build -f apps/WordHelper/Dockerfile     -t extras/wordhelper:0.4.19 .
docker build -f apps/ServiceTable/Dockerfile   -t extras/servicetable:0.4.19 .
docker build -f apps/IM-Conn/Dockerfile        -t extras/im-conn:0.4.19 .
docker build -f apps/IM-Msg/Dockerfile         -t extras/im-msg:0.4.19 .
docker build -f apps/IM-User/Dockerfile        -t extras/im-user:0.4.19 .
docker build -f apps/LogCentre/Dockerfile      -t extras/logcentre:0.4.19 .
docker build -f apps/Gateway/Dockerfile        -t extras/gateway:0.4.19 .
docker build -f apps/MinioClient/Dockerfile     -t extras/minio-client:0.4.19 .
docker build -f apps/ProxyHelper/Dockerfile    -t extras/proxy-helper:0.4.19 .
docker build -f apps/Push/Dockerfile           -t extras/push:0.4.19 .

# 8 个客户端 / 工具
docker build -f apps/GrpcClient/Dockerfile            -t extras/grpcclient:0.4.19 .
docker build -f apps/PushClient/TcpClient/Dockerfile   -t extras/pushclient-tcp:0.4.19 .
docker build -f apps/PushClient/UdpClient/Dockerfile   -t extras/pushclient-udp:0.4.19 .
docker build -f apps/PushClient/WSClient/Dockerfile    -t extras/pushclient-ws:0.4.19 .
docker build -f apps/IM-Test/TCP/Dockerfile            -t extras/im-test-tcp:0.4.19 .
docker build -f apps/IM-Test/UDP/Dockerfile            -t extras/im-test-udp:0.4.19 .
docker build -f apps/IM-Test/WS/Dockerfile             -t extras/im-test-ws:0.4.19 .
docker build -f apps/ServiceTableClient/Dockerfile     -t extras/servicetable-client:0.4.19 .
```

> 注意：不要在 `apps/<App>/` 目录里执行 `docker build .`。构建上下文必须是仓库根，
> 否则 `COPY common/` 与 `replace ../../common` 都会失败。

### 3.3 交叉构建

```bash
docker buildx build --platform linux/arm64 -f apps/BlockWord/Dockerfile -t extras/blockword:0.4.19 .
```

Dockerfile 里声明了 `ARG TARGETOS/TARGETARCH`（默认 `linux/amd64`），`--platform` 会自动注入。

### 3.4 构建缓存的关键顺序

所有 Dockerfile 都是这个顺序，否则会报
`replacement directory /src/common does not exist`：

1. `COPY common/go.mod common/go.sum ./common/`
2. `COPY apps/<App>/go.mod apps/<App>/go.sum ./apps/<App>/`
3. `RUN cd apps/<App> && go mod download`
4. `COPY common/ ./common/`、`COPY apps/<App>/ ./apps/<App>/`
5. `RUN go build -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/app .`

两个只有标准库依赖的客户端（`PushClient/TcpClient`、`PushClient/UdpClient`）没有 `go.sum`、也没有
common replace，因此跳过 1/3 步；`ServiceTableClient` 仓库里没有 go.mod（纯标准库单文件 main 包），
Dockerfile 在 builder 内部临时 `go mod init`，不向仓库新增任何 go.mod。

---

## 4. 运行单个容器

镜像内已带默认配置，运行时挂载同路径文件即可覆盖：

```bash
# BlockWord（需要 redis 可达）
docker run -d --name blockword \
  -p 11231:11231 -p 11232:11232 \
  -v "$PWD/deploy/configs/blockword/app.yaml:/app/configs/app.yaml:ro" \
  extras/blockword:0.4.19

# WordHelper（容器内 Werkdir=/app，转码临时文件写 /app/temp）
docker run -d --name wordhelper -p 11251:11251 -p 11252:11252 \
  -v "$PWD/deploy/configs/wordhelper/app.yaml:/app/configs/app.yaml:ro" \
  extras/wordhelper:0.4.19

# 客户端工具（一次性执行）
docker run --rm extras/grpcclient:0.4.19
docker run --rm -e PUSH_TCP_ADDR=host.docker.internal:1243 extras/pushclient-tcp:0.4.19
```

---

## 5. docker compose 一键部署

```bash
docker compose -f deploy/docker-compose.yml up -d            # 13 个服务端 + 基础设施
docker compose -f deploy/docker-compose.yml ps
docker compose -f deploy/docker-compose.yml logs -f push
docker compose -f deploy/docker-compose.yml down             # 停止（保留卷）
docker compose -f deploy/docker-compose.yml down -v          # 连同数据卷一起删
```

基础设施：`redis:7-alpine`、`mysql:8.0`、`minio/minio`、`nsqio/nsq`（`nsqd` + `nsqlookupd`）、`mongo:6`、
`extras/logcentre`。它们都带 `healthcheck`，服务端通过 `depends_on: condition: service_healthy`
等待依赖就绪。

**host 端口**：13 个服务端的端口都按「宿主端口 = 容器端口」发布（11231/11232、12333/12334、
12361/12362、11251/11252、1281/1282、29121-29124、29125/29126、29127/29128、22222、22223/udp、
8181、8282、8111、1241-1244）。基础设施默认**不发布宿主端口**（避免和本机已有的
redis/mysql/minio 冲突），需要调试时在 compose 里临时加 `ports` 即可。

### 5.1 客户端 / 工具（tools profile）

8 个客户端镜像放在 `profiles: ["tools"]`，默认不启动：

```bash
docker compose -f deploy/docker-compose.yml --profile tools run --rm im-test-tcp
docker compose -f deploy/docker-compose.yml --profile tools run --rm grpcclient
docker compose -f deploy/docker-compose.yml --profile tools run --rm servicetable-client
```

地址已由 compose 的 `environment` 指向服务名（例如 `IM_TCP_ADDR=im-conn:29123`、
`IM_USER_GRPC_ADDR=im-user:29128`、`PUSH_TCP_ADDR=push:1243`、`PUSH_WS_URL=ws://push:1241`）。

> UDP 客户端的主机名：`PushClient/UdpClient` 与 `IM-Test/UDP` 都已在代码里做了兼容
> （先 `net.ParseIP`，失败再用 `net.LookupHost` 解析域名），所以 compose 网络内可以直接填
> `push` / `im-conn` 这类服务名；本机调试时也可以用 `localhost` 或 IP。

---

## 6. 配置（configs）与可写目录

### 6.1 配置挂载

`deploy/configs/<app>/app.yaml` 是 **compose 网络内可用**的版本（地址都是服务名），字段与
`common/conf/conf.go` 的 yaml tag 一一对应：

| 配置段 | compose 内取值 | 说明 |
| --- | --- | --- |
| `redis` | `redis:6379` | BlockWord/ShortLink/Push |
| `mysql[]` | `mysql:3306` | IM-Msg/IM-User；`host` 是「主机:端口」，DSN 里拼成 `tcp(host)/db` |
| `minio` | `minio:9000` | MinioClient；`access/secret` 对应 compose 的 `MINIO_ROOT_USER/PASSWORD` |
| `nsq.producer` | `nsqd:4150` | Push 的生产者直连 nsqd |
| `nsq.consumer` | `nsqlookupd:4161` | Push 的消费者走 `ConnectToNSQLookupd`，必须是 lookupd 的 HTTP 端口 |
| `mongo.host` | `mongo:27017` | Push；连接串为 `mongodb://root:root123@mongo:27017`（默认 authSource=admin） |
| `logCentre` | `logcentre:22223` | 所有服务统一把日志 UDP 发给 LogCentre（LogCentre 自身不配这一段） |

应用工作目录是 `/app`，读取的是 `./configs/app.yaml`；容器内已带默认（开发机地址）配置，compose
再把它覆盖成网络内地址。

### 6.2 可写目录与数据卷

| 服务 | 写盘内容 | 处理方式 |
| --- | --- | --- |
| LogCentre | `./logs/*.log`、`./data.db`（boltDB） | 最终阶段 **alpine:3.20**，`/app` 属主 65532；compose 把 named volume `logcentre-data` 挂到 `/app` |
| ServiceTable | `./log.data`（raft 日志） | 最终阶段 **alpine:3.20**，`/app` 属主 65532；compose 把 `servicetable-data` 挂到 `/app` |
| WordHelper | `./temp/`、LibreOffice 的 `HOME` | 最终阶段 debian，`/app/temp` 属主 65532，`ENV HOME=/app/temp` |
| 其它服务 | 不写盘，日志走 stdout | scratch，`/app` 只读（configs 属主 65532 便于只读） |

为什么这两个服务不用 scratch：scratch 镜像里通过 `COPY --chown` 出来的文件属主是 65532，但
隐式创建的 `/app` 目录仍是 `root:root`，非 root 进程无法在 `/app` 下新建 `logs/` 或 `data.db`。
alpine 只多 8~10MB，换来可写目录可以 `chown`，是值得的取舍。

这两个镜像把**二进制放在 `/usr/local/bin/app`**，`/app` 里只有 configs/可写目录，因此 named volume
挂 `/app` 不会遮住二进制。首次挂载空卷时 Docker 会把镜像内 `/app` 的内容与属主（65532）复制进卷，
所以 `logs/`、`data.db`、`log.data` 都可写且可持久化。compose 对这两个服务的
`app.yaml` 采用「父卷 + 子路径 bind」的嵌套挂载（先挂 `/app` 卷，再挂 `configs/app.yaml`），
Docker 会按声明顺序叠加子挂载，属于受支持用法。

> WordHelper 的 `/app/temp` 不挂卷：转码临时文件不需要跨容器保留，容器层可写即可。

### 6.3 MySQL 初始化

`deploy/mysql-init/01-init.sql` 会在 mysql 容器**首次启动**时执行：

```sql
CREATE DATABASE IF NOT EXISTS `imtest`  ...;
CREATE DATABASE IF NOT EXISTS `imtest2` ...;
```

官方镜像的 `MYSQL_DATABASE` 只会建一个库，所以第二个库由这个脚本补齐；业务表由 IM-Msg/IM-User
启动时的 gorm AutoMigrate 自动创建。账号是演示用的 `root/root123`（`MYSQL_ROOT_HOST=%`），
**生产环境请改为专用账号并收紧权限**。

---

## 7. 镜像体积取舍

| 镜像 | 基础镜像 / 内容 | 预估大小 |
| --- | --- | --- |
| 纯 Go 服务（10 个） | `scratch` + 静态二进制 + `ca-certificates.crt` + `zoneinfo` + configs | 约 10~20MB |
| ImgHelper | 同上 + 字体 ttf（约 2MB） | 约 12~22MB |
| LogCentre、ServiceTable | `alpine:3.20`（ca-certificates + tzdata）+ 二进制 + configs | 约 15~25MB |
| WordHelper | `debian:bookworm-slim` + tesseract-ocr/chi_sim + liblept5/libtesseract5 + LibreOffice 三件套（writer/calc/impress nogui）+ fonts-wqy-zenhei | 约 400~600MB |
| 客户端/工具（8 个） | `scratch` + 静态二进制 | 约 5~15MB |

为什么 WordHelper 这么大、为什么不做小：

- OCR 需要 `libtesseract5` + `liblept5` + `chi_sim` 语言包；
- 文档转 pdf/html/jpg 调用 `libreoffice`，即使只装 **nogui** 组件，也必然拖入
  `libreoffice-core-nogui`、`libreoffice-common` 及一堆 lib 依赖；
- 中文字体 `fonts-wqy-zenhei`（约 16MB）保证导出文档/水印中文可见；
- gojieba（C++）与 gosseract（C）决定了构建阶段必须 CGO + g++ + dev 包，最终阶段也必须是
  带 glibc 的 Debian，不能用 alpine/scratch。

优化点已经用上：`--no-install-recommends`（避免 java、GUI、帮助包）、
`libreoffice-writer-nogui libreoffice-calc-nogui libreoffice-impress-nogui`
（而不是元包 `libreoffice-nogui`，能少装 base/draw 之外的组件集）、
`rm -rf /var/lib/apt/lists/* /tmp/* /var/tmp/*`、builder 与运行时分阶段（编译器不进最终镜像）。

---

## 8. 环境变量覆盖表（客户端 / 工具）

| 镜像 | 环境变量（Dockerfile 默认值 → compose 值） |
| --- | --- |
| inner im-conn | `IM_USER_GRPC_ADDR`（默认 `im-user:29128`） |
| grpcclient | `BLOCKWORD_GRPC_ADDR`（`blockword:11232`）、`WORDHELPER_GRPC_ADDR`（`wordhelper:11252`） |
| pushclient-tcp | `PUSH_TCP_ADDR`（`push:1243`） |
| pushclient-udp | `PUSH_UDP_HOST`（默认 `push`，支持域名）、`PUSH_UDP_PORT`（`1244`） |
| pushclient-ws | `PUSH_WS_URL`（`ws://push:1241`） |
| im-test-tcp | `IM_TCP_ADDR`（`im-conn:29123`） |
| im-test-udp | `IM_UDP_HOST`（`im-conn`）、`IM_UDP_PORT`（`29124`） |
| im-test-ws | `IM_LOGIN_URL`（`http://im-user:29127/login`）、`IM_WS_URL`（`ws://im-conn:29121`） |

`common/conf` 也支持 `RUNMODE` 环境变量切换配置文件（`RUNMODE=dev` → `configs/dev.yaml`），
镜像内只带 `app.yaml`，如需 dev/test 配置请自行挂载。

---

## 9. 静态自检

由于开发机没有 Docker（也没有 WSL/gcc），仓库内提供静态校验脚本，覆盖任务要求的全部检查项：

```bash
bash deploy/verify-static.sh                                        # Linux / macOS / WSL / Git Bash
powershell -ExecutionPolicy Bypass -File deploy\verify-static.ps1   # Windows
```

检查内容（PS 与 bash 版本一致）：

1. 每个 `apps/**/main.go` 目录都有 Dockerfile，21 个预期镜像全部齐全；
2. 每个 Dockerfile 里 `COPY`（非 `--from`）的源路径在仓库中真实存在；
3. 最终阶段 `USER` 非 root；scratch 阶段必须是 `65532:65532`；
4. WordHelper 最终阶段 `debian:bookworm-slim`，有 `--no-install-recommends` 与
   `rm -rf /var/lib/apt/lists`，builder 有 `CGO_ENABLED=1`、`libtesseract-dev`、`libleptonica-dev`；
5. LogCentre/ServiceTable 最终阶段 `alpine:3.20` 且有 `chown` 65532；
6. `go.mod` 的 COPY 顺序在 `go mod download` 之前（含 common replace 场景）；
7. `EXPOSE` 端口集合 == 对应 `deploy/configs/<app>/app.yaml` 中 `httpServer/grpcServer/tcpServer/udpServer` 的 `prod`；
8. `deploy/build.sh` 与 `deploy/build.ps1` 都覆盖 21 个镜像且条目数=21；
9. compose 引用的 `./configs/**/app.yaml` 全部存在、compose 引用了全部 21 个镜像、
   客户端在 `tools` profile、基础设施有 healthcheck、Push 的 nsq 地址正确；
10. `.dockerignore` 存在且没有误排除 `apps/`、`common/`；
11. `.gitignore` 没有忽略 `go.sum`（`go.sum` 可提交），`common/go.sum` 存在。

**本次执行结果（2026-12-14，Windows PowerShell 5.1）**：411 项检查，0 失败
（`=== done: 411 checks, 0 failures ===`，`ALL CHECKS PASSED`）。
另外对 20 个 app module 逐个执行了 `go list ./...` 作为编译可解析性验证（见提交报告）。

---

## 10. 已知限制 / 风险点

1. **未真正执行 docker build**：开发机没有 Docker/WSL/gcc。Dockerfile 已按 Docker 语法静态校验，
   但首次真机构建仍建议先单独构建 `wordhelper`（CGO 依赖最多）和 `logcentre`（可写目录），
   再批量构建其余镜像。
2. **WordHelper 的 LibreOffice 运行时**：容器内以 65532 运行，`HOME=/app/temp` 必须可写；
   如果你替换了 `debian:bookworm-slim` 或自定义挂载 `/app`，请保证该目录对 65532 可写。
   `libreoffice-writer-nogui/calc-nogui/impress-nogui` 已核实存在于 bookworm（4:7.4.7 系列），
   若上游下架可回退到元包 `libreoffice-nogui`。
3. **healthcheck 依赖基础镜像自带工具**：`minio` 用 `curl`、`nsq` 用 busybox `wget`、
   `mysql` 用 `mysqladmin`、`mongo:6` 用 `mongosh`。若你锁定到精简过工具的镜像版本，
   需要把对应 healthcheck 改成等价方式或删掉（服务端依赖当前是 `condition: service_healthy`）。
4. **LogCentre / ServiceTable 的可写卷属主**：依赖 Docker「空 named volume 首次挂载复制镜像目录内容
   与属主」的行为。若你手动清空卷或用外部 driver 预创建卷（root:root），需要
   `docker compose down -v` 重建，或 `docker exec -u 0 ... chown -R 65532:65532 /app`。
5. **Push 的 mongo 连接串没有显式 authSource**：代码拼的是
   `mongodb://user:password@host`，MongoDB 驱动默认 `authSource=admin`，因此 compose 用
   root 账号（admin 库）可以连上；若换成业务库账号请调整。
6. **UDP 客户端主机名**：两个 UDP 客户端已兼容域名（`net.LookupHost` 兜底），但 gathertool 的
   UDP 客户端本身只接受 IP，因此域名解析放在 extras 的客户端代码里做；如果以后替换掉这层代码，
   compose 网络内需要改回先解析容器 IP 再传环境变量。
7. **ServiceTable 单节点**：`deploy/configs/servicetable/app.yaml` 里 `cluster.open=false`；
   多节点 raft 需要在 compose 里为每个节点加独立端口映射/固定 IP 并改 `myAddr`/`initCluster`。
8. **MySQL 演示弱口令**：`root/root123`、`MYSQL_ROOT_HOST=%` 只为本地一键起服务方便，
   生产必须替换。
9. **基础设施端口未发布**：compose 里 redis/mysql/minio/nsq/mongo 未映射宿主端口；需要本机调试时
   临时在对应 service 加 `ports`。`minio` 控制台端口 9001 同理。
10. **`apps/ServiceTableClient/` 没有 go.mod**：Dockerfile 在 builder 内临时 `go mod init`
   （不提交仓库）。如果你以后要本地编译它，需要自己在该目录 `go mod init`。
11. **构建需要网络**：`go mod download` 与 apt/apk 安装都实时联网；离线构建请先预热
    `docker build` 缓存或配置代理/私有 GOPROXY。
12. **旧 Dockerfile 已重写**：`apps/{BlockWord,ShortLink,Push,ImgHelper,WordHelper,ServiceTable,
    MinioClient,ProxyHelper,Gateway}/Dockerfile` 原来是「单阶段 alpine + root + 预编译二进制 +
   登录 registry」的方式，现已统一为多阶段 + scratch/alpine/debian + 非 root + 镜像内 configs。

---

## 11. 目录结构

```
deploy/
├── docker-compose.yml          # 13 服务端 + 基础设施 + 8 客户端（tools profile）
├── build.sh                    # 批量构建（bash）
├── build.ps1                   # 批量构建（PowerShell）
├── verify-static.sh            # 静态自检（bash）
├── verify-static.ps1           # 静态自检（PowerShell）
├── mysql-init/01-init.sql      # 建 imtest / imtest2 两个库
├── configs/
│   ├── blockword/app.yaml      shortlink/ imghelper/ wordhelper/ servicetable/
│   ├── im-conn/ im-msg/ im-user/ logcentre/ gateway/ minio-client/ proxy-helper/ push/
└── README.md
```

根目录新增 `.dockerignore`（构建上下文瘦身，但保留 `apps/`、`common/`、`configs/`、`ttf/`）。
`build/*.sh`（6 个旧脚本）已重写为调用对应 Dockerfile 的构建脚本，去掉了硬编码 registry 账号密码、
`go mod vendor`/本地 `go build` 步骤与临时二进制清理逻辑。
