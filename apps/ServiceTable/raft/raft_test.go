package raft

import (
	"net"
	"os"
	"strings"
	"testing"
)

func TestGetUdpAddr(t *testing.T) {
	addr := getUdpAddr("127.0.0.1:12345")
	if addr.IP.String() != "127.0.0.1" {
		t.Fatalf("IP = %v, want 127.0.0.1", addr.IP)
	}
	if addr.Port != 12345 {
		t.Fatalf("Port = %d, want 12345", addr.Port)
	}
}

func TestNewLogDataAndToStr(t *testing.T) {
	oldAddr := MyAddr
	defer func() { MyAddr = oldAddr }()
	MyAddr = "127.0.0.1:9999"
	oldIndex := Index
	Index = 10

	data := NewLogData("KVAdd k v")
	if data.Index != 11 {
		t.Fatalf("Index 自增后 = %d, want 11", data.Index)
	}
	if data.Term != "127.0.0.1:9999" {
		t.Fatalf("Term = %q, want MyAddr", data.Term)
	}
	if data.Command != "KVAdd k v" {
		t.Fatalf("Command = %q", data.Command)
	}
	str := data.ToStr()
	if !strings.HasPrefix(str, "11&127.0.0.1:9999&KVAdd k v\n") {
		t.Fatalf("ToStr = %q", str)
	}
	Index = oldIndex
}

func TestToObjRoundtrip(t *testing.T) {
	in := &LogData{Index: 42, Term: "127.0.0.1:1", Command: "SetAdd k a,b"}
	// ToStr 末尾带换行符，ToObj 不做 Trim，直接喂回会带上 "\n"，
	// 用去掉换行的串验证字段解析本身。
	out := &LogData{}
	out.ToObj(strings.TrimSuffix(in.ToStr(), "\n"))
	if out.Index != 42 || out.Term != "127.0.0.1:1" || out.Command != "SetAdd k a,b" {
		t.Fatalf("ToObj 反序列化 = %+v", out)
	}
}

// ToObj 不处理行尾换行，ToStr -> ToObj 直接往返时 Command 会带 "\n"（疑似缺陷；
// 生产里 LogDataToMemory 用 bufio.ReadLine 去掉了换行，所以回放正常）。
func TestToObjKeepsTrailingNewline(t *testing.T) {
	in := &LogData{Index: 7, Term: "t", Command: "KVAdd a b"}
	out := &LogData{}
	out.ToObj(in.ToStr())
	if out.Command != "KVAdd a b\n" {
		t.Fatalf("当前 ToObj 保留换行，Command = %q，快照预期 %q", out.Command, "KVAdd a b\n")
	}
}

func TestToObjMalformed(t *testing.T) {
	cases := []string{"", "onlytwo&parts", "a&b&c&d", "&"}
	for _, s := range cases {
		out := &LogData{Index: 1, Term: "t", Command: "c"}
		out.ToObj(s)
		if out.Index != 1 || out.Term != "t" || out.Command != "c" {
			t.Fatalf("非法输入 %q 不应修改对象, 实际 %+v", s, out)
		}
	}
}

func TestLogDataWrite(t *testing.T) {
	t.Chdir(t.TempDir())
	oldAddr := MyAddr
	oldIndex := Index
	defer func() {
		MyAddr = oldAddr
		Index = oldIndex
	}()
	MyAddr = "127.0.0.1:8888"
	Index = 0

	d1 := NewLogData("KVAdd a b")
	d1.Write()
	d2 := NewLogData("KVDel a")
	d2.Write()

	b, err := os.ReadFile("log.data")
	if err != nil {
		t.Fatalf("读取 log.data 失败: %v", err)
	}
	content := string(b)
	if !strings.Contains(content, d1.ToStr()) || !strings.Contains(content, d2.ToStr()) {
		t.Fatalf("log.data 内容 = %q，应包含两条日志", content)
	}
	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("log.data 应有 2 行, 实际 %d 行: %q", len(lines), content)
	}
}

func TestJoinClusterTable(t *testing.T) {
	oldCluster := Cluster
	defer func() { Cluster = oldCluster }()
	Cluster = []string{"127.0.0.1:10001", "127.0.0.1:10002"}
	join()
	if len(ClusterTable) != 2 {
		t.Fatalf("ClusterTable 长度 = %d, want 2", len(ClusterTable))
	}
	if ClusterTable["127.0.0.1:10001"] == nil || ClusterTable["127.0.0.1:10001"].Port != 10001 {
		t.Fatalf("ClusterTable 缺少 10001 节点")
	}
}

func TestStartClusterDisabled(t *testing.T) {
	IsCluster = false
	StartCluster() // 应直接返回，不启动任何东西
	if rafter != nil {
		t.Fatalf("未开启集群时不应初始化 rafter")
	}
}

func TestStartClusterEnabled(t *testing.T) {
	if _, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0}); err != nil {
		t.Skipf("无法在本地分配 UDP 端口: %v", err)
	}
	IsCluster = true
	MyAddr = "127.0.0.1:0" // 让内核分配随机端口，避免端口冲突
	Cluster = []string{}
	StartCluster()
	if rafter == nil {
		t.Fatalf("开启集群后 rafter 不应为 nil")
	}
	if rafter.Conn == nil {
		t.Fatalf("rafter.Conn 不应为 nil")
	}
	port := rafter.Conn.LocalAddr().(*net.UDPAddr).Port
	if port <= 0 {
		t.Fatalf("监听的 UDP 端口 = %d, 应 > 0", port)
	}
}
