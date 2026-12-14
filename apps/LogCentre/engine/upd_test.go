package engine

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mangenotwork/extras/common/boltdb"
	"github.com/mangenotwork/extras/common/conf"
)

// Log2File 打开文件后没有 Close（句柄泄漏），Windows 上会让 t.TempDir 的 RemoveAll 失败。
// 所以这里手工建临时目录，清理时忽略错误。
func tempWorkspace(t *testing.T) {
	t.Helper()
	dir, err := os.MkdirTemp("", "logcentre-engine-*")
	if err != nil {
		t.Fatalf("创建临时目录失败: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Chdir(dir)
}

func mkLogsDir(t *testing.T) {
	t.Helper()
	if err := os.Mkdir("logs", 0755); err != nil && !os.IsExist(err) {
		t.Fatalf("创建 logs 目录失败: %v", err)
	}
}

func TestLog2File(t *testing.T) {
	tempWorkspace(t)
	mkLogsDir(t)

	payload := "Log2FileTest|hello"
	data := append([]byte("1"), []byte(payload)...)
	Log2File(data, len(data), "127.0.0.1")

	files, err := filepath.Glob("logs/Log2FileTest-*.log")
	if err != nil || len(files) != 1 {
		t.Fatalf("logs 下应有 1 个日志文件, files=%v err=%v", files, err)
	}
	content, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatalf("读取日志文件失败: %v", err)
	}
	if string(content) != "127.0.0.1|"+payload {
		t.Fatalf("日志内容 = %q, want %q", string(content), "127.0.0.1|"+payload)
	}
}

// Log2File 的文件名取 data[1:n] 按 "|" 切分后的第一段；
// 由于 strings.Split 永远至少返回 1 段，name 默认值(来源 IP)实际不可达（可疑逻辑）。
func TestLog2FileFirstSegmentAsName(t *testing.T) {
	tempWorkspace(t)
	mkLogsDir(t)

	data := []byte("1no-separator")
	Log2File(data, len(data), "10.0.0.8")
	files, err := filepath.Glob("logs/no-separator-*.log")
	if err != nil || len(files) != 1 {
		t.Fatalf("文件名应为首个分段 no-separator, files=%v err=%v", files, err)
	}
	if _, err := os.Stat("logs/10.0.0.8-" + time.Now().Format("20060102") + ".log"); err == nil {
		t.Fatalf("当前实现不会用来源 IP 作为文件名（nameList 恒非空）")
	}
}

func TestHttpLog(t *testing.T) {
	tempWorkspace(t)

	// 协议：1 字节类型 + appName#timestamp#ip#method#url#code#reqTime
	data := []byte("2TestHttp#1700000000#1.2.3.4#GET#/v1/x#200#12.5")
	HttpLog(data, len(data))

	if _, err := os.Stat(BoltdbFileName); err != nil {
		t.Fatalf("data.db 未创建: %v", err)
	}
	bo, err := boltdb.NewBoltDB(BoltdbFileName)
	if err != nil {
		t.Fatalf("打开 data.db 失败: %v", err)
	}
	defer bo.Close()

	list, err := bo.GetTable()
	if err != nil {
		t.Fatalf("GetTable 失败: %v", err)
	}
	found := false
	for _, v := range list {
		if v == "TestHttp-http-req" {
			found = true
		}
	}
	if !found {
		t.Fatalf("table 列表 = %v, 应包含 TestHttp-http-req", list)
	}

	raw, err := bo.Select("TestHttp-http-req", "1700000000")
	if err != nil || raw == "" {
		t.Fatalf("Select 失败: %v raw=%q", err, raw)
	}
	var got HttpRepLog
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("日志 JSON 解析失败: %v raw=%s", err, raw)
	}
	if got.AppName != "TestHttp" || got.Ip != "1.2.3.4" || got.Method != "GET" ||
		got.Url != "/v1/x" || got.Code != "200" || got.ReqTime != "12.5" || got.Timestamp != "1700000000" {
		t.Fatalf("HttpRepLog = %+v", got)
	}
}

func TestGrpcLog(t *testing.T) {
	tempWorkspace(t)

	// 协议：1 字节类型 + appName#timestamp#state#link#requestId#method#reqTime
	data := []byte("3TestGrpc#1700000001#ok#/svc#req-1#Method#8.5")
	GrpcLog(data, len(data))

	bo, err := boltdb.NewBoltDB(BoltdbFileName)
	if err != nil {
		t.Fatalf("打开 data.db 失败: %v", err)
	}
	defer bo.Close()

	raw, err := bo.Select("TestGrpc-grpc", "1700000001")
	if err != nil || raw == "" {
		t.Fatalf("Select 失败: %v raw=%q", err, raw)
	}
	var got GrpcReqLog
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("日志 JSON 解析失败: %v raw=%s", err, raw)
	}
	if got.AppName != "TestGrpc" || got.State != "ok" || got.Link != "/svc" ||
		got.RequestId != "req-1" || got.Method != "Method" || got.ReqTime != "8.5" {
		t.Fatalf("GrpcReqLog = %+v", got)
	}
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

func freeUDPPort(t *testing.T) int {
	t.Helper()
	l, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Skipf("无法分配本地 UDP 端口: %v", err)
	}
	port := l.LocalAddr().(*net.UDPAddr).Port
	_ = l.Close()
	return port
}

func TestStartUdp(t *testing.T) {
	tempWorkspace(t)
	mkLogsDir(t)

	port := freeUDPPort(t)
	conf.Arg.UdpServer = &conf.UdpServer{Open: true, Prod: strconv.Itoa(port)}
	StartUdp() // 异步 goroutine 监听 0.0.0.0:port

	conn, err := net.DialUDP("udp", nil, &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: port})
	if err != nil {
		t.Fatalf("UDP Dial 失败: %v", err)
	}
	defer conn.Close()

	// 类型 1：写日志文件。首包可能早于 goroutine 就绪，循环发送直到文件出现。
	logPath := ""
	for i := 0; i < 100; i++ {
		_, _ = conn.Write([]byte("1UdpTestApp|hello-udp"))
		if waitFor(t, 100*time.Millisecond, func() bool {
			files, _ := filepath.Glob("logs/UdpTestApp-*.log")
			if len(files) == 1 {
				logPath = files[0]
				b, err := os.ReadFile(files[0])
				return err == nil && strings.Contains(string(b), "hello-udp")
			}
			return false
		}) {
			break
		}
	}
	if logPath == "" {
		t.Fatalf("UDP 类型 1 日志未写入 logs/")
	}

	// 类型 2：HTTP 日志写 boltdb
	httpData := []byte("2UdpHttp#1700000002#1.2.3.4#POST#/udp#201#3.3")
	ok := false
	for i := 0; i < 100 && !ok; i++ {
		_, _ = conn.Write(httpData)
		ok = waitFor(t, 100*time.Millisecond, func() bool {
			if _, err := os.Stat(BoltdbFileName); err != nil {
				return false
			}
			bo, err := boltdb.NewBoltDB(BoltdbFileName)
			if err != nil {
				return false
			}
			defer bo.Close()
			raw, err := bo.Select("UdpHttp-http-req", "1700000002")
			return err == nil && raw != ""
		})
	}
	if !ok {
		t.Fatalf("UDP 类型 2 日志未写入 data.db")
	}
}
