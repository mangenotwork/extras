package conf

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeConfig 在临时目录下写 configs/<name>, 并把工作目录切换到该临时目录.
// InitConf 固定读取 <cwd>/configs/<file>, 因此必须切换 cwd 后再调用.
func writeConfig(t *testing.T, fileName, content string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "configs"), 0755); err != nil {
		t.Fatalf("mkdir configs err = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "configs", fileName), []byte(content), 0644); err != nil {
		t.Fatalf("write config err = %v", err)
	}
	t.Chdir(dir)
}

func resetArg() {
	Arg = Configs{}
}

func TestInitConfMissingFilePanics(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	resetArg()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatalf("InitConf with missing configs/app.yaml expected panic, got none")
		}
		msg, ok := r.(string)
		if !ok || !strings.Contains(msg, "未找到配置文件") {
			t.Fatalf("panic value = %v, want message contains 未找到配置文件", r)
		}
	}()
	InitConf()
}

func TestInitConfInvalidYamlPanics(t *testing.T) {
	writeConfig(t, "app.yaml", "app: [unclosed\n")
	resetArg()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatalf("InitConf with invalid yaml expected panic, got none")
		}
		msg, ok := r.(string)
		if !ok || !strings.Contains(msg, "启动失败") {
			t.Fatalf("panic value = %v, want message contains 启动失败", r)
		}
	}()
	InitConf()
}

func TestInitConfParseAppYaml(t *testing.T) {
	const yamlContent = `
app:
  name: unit-test-app
  runType: dev
httpServer:
  open: true
  prod: ":8080"
grpcServer:
  open: true
  prod: ":9090"
  log: true
grpcClient:
  prod: "127.0.0.1:9090"
tcpServer:
  open: false
  prod: ":7070"
udpServer:
  open: false
  prod: ":6060"
redis:
  host: 127.0.0.1
  port: "6379"
  db: 3
  password: pwd
  maxidle: 10
  maxactive: 100
mysql:
  - dbname: db1
    user: u1
    password: p1
    host: 127.0.0.1:3306
  - dbname: db2
    user: u2
    password: p2
    host: 127.0.0.1:3307
mqType: nsq
nsq:
  producer: 127.0.0.1:4150
  consumer: 127.0.0.1:4161
rabbit:
  addr: 127.0.0.1:5672
  user: ru
  password: rp
kafka:
  addr: 127.0.0.1:9092
mongo:
  host: 127.0.0.1:27017
  user: mu
  password: mp
ttf: ttf-value
cluster:
  open: true
  myAddr: 127.0.0.1:8080
  initCluster: 127.0.0.1:8081
logCentre:
  host: 127.0.0.1
  prod: 9999
minio:
  host: 127.0.0.1:9000
  access: ak
  secret: sk
jwt:
  secret: my-secret
  expire: 60
`
	writeConfig(t, "app.yaml", yamlContent)
	resetArg()
	InitConf()

	if Arg.App == nil || Arg.App.Name != "unit-test-app" || Arg.App.RunType != "dev" {
		t.Fatalf("Arg.App = %+v, want name=unit-test-app runType=dev", Arg.App)
	}
	if Arg.HttpServer == nil || !Arg.HttpServer.Open || Arg.HttpServer.Prod != ":8080" {
		t.Fatalf("Arg.HttpServer = %+v", Arg.HttpServer)
	}
	if Arg.GrpcServer == nil || !Arg.GrpcServer.Open || Arg.GrpcServer.Prod != ":9090" || !Arg.GrpcServer.Log {
		t.Fatalf("Arg.GrpcServer = %+v", Arg.GrpcServer)
	}
	if Arg.GrpcClient == nil || Arg.GrpcClient.Prod != "127.0.0.1:9090" {
		t.Fatalf("Arg.GrpcClient = %+v", Arg.GrpcClient)
	}
	if Arg.TcpServer == nil || Arg.TcpServer.Open || Arg.TcpServer.Prod != ":7070" {
		t.Fatalf("Arg.TcpServer = %+v", Arg.TcpServer)
	}
	if Arg.UdpServer == nil || Arg.UdpServer.Open || Arg.UdpServer.Prod != ":6060" {
		t.Fatalf("Arg.UdpServer = %+v", Arg.UdpServer)
	}
	if Arg.Redis == nil {
		t.Fatalf("Arg.Redis is nil")
	}
	if Arg.Redis.Host != "127.0.0.1" || Arg.Redis.Port != "6379" || Arg.Redis.DB != 3 ||
		Arg.Redis.Password != "pwd" || Arg.Redis.MaxIdle != 10 || Arg.Redis.MaxActive != 100 {
		t.Fatalf("Arg.Redis = %+v", Arg.Redis)
	}
	if len(Arg.Mysql) != 2 || Arg.Mysql[0].DBName != "db1" || Arg.Mysql[1].Host != "127.0.0.1:3307" {
		t.Fatalf("Arg.Mysql = %+v", Arg.Mysql)
	}
	if Arg.MqType != "nsq" {
		t.Fatalf("Arg.MqType = %q, want nsq", Arg.MqType)
	}
	if Arg.Nsq == nil || Arg.Nsq.Producer != "127.0.0.1:4150" || Arg.Nsq.Consumer != "127.0.0.1:4161" {
		t.Fatalf("Arg.Nsq = %+v", Arg.Nsq)
	}
	if Arg.Rabbit == nil || Arg.Rabbit.Addr != "127.0.0.1:5672" || Arg.Rabbit.User != "ru" {
		t.Fatalf("Arg.Rabbit = %+v", Arg.Rabbit)
	}
	if Arg.Kafka == nil || Arg.Kafka.Addr != "127.0.0.1:9092" {
		t.Fatalf("Arg.Kafka = %+v", Arg.Kafka)
	}
	if Arg.Mongo == nil || Arg.Mongo.Host != "127.0.0.1:27017" || Arg.Mongo.User != "mu" {
		t.Fatalf("Arg.Mongo = %+v", Arg.Mongo)
	}
	if Arg.TTF != "ttf-value" {
		t.Fatalf("Arg.TTF = %q", Arg.TTF)
	}
	if Arg.Cluster == nil || !Arg.Cluster.Open || Arg.Cluster.MyAddr != "127.0.0.1:8080" || Arg.Cluster.InitCluster != "127.0.0.1:8081" {
		t.Fatalf("Arg.Cluster = %+v", Arg.Cluster)
	}
	// LogCentre.Port 的 yaml tag 是 "prod", 这里记录真实行为
	if Arg.LogCentre == nil || Arg.LogCentre.Host != "127.0.0.1" || Arg.LogCentre.Port != 9999 {
		t.Fatalf("Arg.LogCentre = %+v", Arg.LogCentre)
	}
	if Arg.Minio == nil || Arg.Minio.Host != "127.0.0.1:9000" || Arg.Minio.Access != "ak" || Arg.Minio.Secret != "sk" {
		t.Fatalf("Arg.Minio = %+v", Arg.Minio)
	}
	// 显式配置的 jwt 不应被默认值覆盖
	if Arg.Jwt == nil || Arg.Jwt.Secret != "my-secret" || Arg.Jwt.Expire != 60 {
		t.Fatalf("Arg.Jwt = %+v, want secret=my-secret expire=60", Arg.Jwt)
	}
}

func TestInitConfJwtDefaults(t *testing.T) {
	// 未配置 jwt 节点: 应填充默认值 secret=mange-extras / expire=3600
	writeConfig(t, "app.yaml", "app:\n  name: no-jwt\n")
	resetArg()
	InitConf()

	if Arg.Jwt == nil {
		t.Fatalf("Arg.Jwt is nil after InitConf")
	}
	if Arg.Jwt.Secret != "mange-extras" {
		t.Fatalf("Arg.Jwt.Secret = %q, want mange-extras", Arg.Jwt.Secret)
	}
	if Arg.Jwt.Expire != 3600 {
		t.Fatalf("Arg.Jwt.Expire = %d, want 3600", Arg.Jwt.Expire)
	}
	if Arg.App == nil || Arg.App.Name != "no-jwt" {
		t.Fatalf("Arg.App = %+v", Arg.App)
	}
}

func TestInitConfJwtPartialDefaults(t *testing.T) {
	// 只配置 secret: expire 应取默认值
	writeConfig(t, "app.yaml", "jwt:\n  secret: only-secret\n")
	resetArg()
	InitConf()

	if Arg.Jwt == nil || Arg.Jwt.Secret != "only-secret" || Arg.Jwt.Expire != 3600 {
		t.Fatalf("Arg.Jwt = %+v, want secret=only-secret expire=3600", Arg.Jwt)
	}
}

func TestInitConfRunModeEnv(t *testing.T) {
	// RUNMODE=dev 时读取 configs/dev.yaml(且不需要 app.yaml)
	t.Setenv("RUNMODE", "dev")
	writeConfig(t, "dev.yaml", "app:\n  name: dev-app\n  runType: dev\nhttpServer:\n  prod: \":18080\"\n")
	resetArg()
	InitConf()

	if Arg.App == nil || Arg.App.Name != "dev-app" {
		t.Fatalf("Arg.App = %+v, want name=dev-app", Arg.App)
	}
	if Arg.HttpServer == nil || Arg.HttpServer.Prod != ":18080" {
		t.Fatalf("Arg.HttpServer = %+v", Arg.HttpServer)
	}
	if Arg.Jwt == nil || Arg.Jwt.Secret != "mange-extras" || Arg.Jwt.Expire != 3600 {
		t.Fatalf("Arg.Jwt = %+v, want default jwt", Arg.Jwt)
	}
}

func TestInitConfRunModeMissingFilePanics(t *testing.T) {
	t.Setenv("RUNMODE", "nope")
	dir := t.TempDir()
	t.Chdir(dir)
	resetArg()
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("InitConf with RUNMODE=nope expected panic, got none")
		}
	}()
	InitConf()
}

func TestFileExists(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(existing, []byte("x"), 0644); err != nil {
		t.Fatalf("WriteFile err = %v", err)
	}
	if !fileExists(existing) {
		t.Fatalf("fileExists(existing) = false, want true")
	}
	if fileExists(filepath.Join(dir, "not-exist.txt")) {
		t.Fatalf("fileExists(non-existent) = true, want false")
	}
	if !fileExists(dir) {
		t.Fatalf("fileExists(dir) = false, want true")
	}
}
