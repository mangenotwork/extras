package service

import (
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/mangenotwork/extras/apps/ServiceTable/model"
	"github.com/mangenotwork/extras/apps/ServiceTable/raft"
	"github.com/mangenotwork/extras/common/conf"
)

func ensureModelInit() {
	model.InitSetData()
	model.InitMapData()
}

func TestCommandDoSetCommands(t *testing.T) {
	ensureModelInit()

	CommandDo("SetAdd ut-cmd-set a,b,") // 末尾空元素应被丢弃
	got := model.SetGet("ut-cmd-set")
	if len(got) != 2 {
		t.Fatalf("CommandDo SetAdd 后 SetGet = %v, want 2 个元素", got)
	}

	CommandDo("SetAdd ut-cmd-set c")
	if got := model.SetGet("ut-cmd-set"); len(got) != 3 {
		t.Fatalf("再次 SetAdd 后 SetGet = %v, want 3 个元素", got)
	}

	// 当前 CommandDo 的 "SetAddExpire" 分支实际调用 SetValueExpire，对不存在的 key 不会创建数据（疑似缺陷）
	CommandDo("SetAddExpire ut-cmd-set-exp v " + int64ToStr(time.Now().Unix()+3600))
	if got := model.SetGet("ut-cmd-set-exp"); len(got) != 0 {
		t.Fatalf("SetAddExpire 回放应（当前缺陷下）不创建数据, 实际 %v", got)
	}

	CommandDo("SetValueExpire ut-cmd-set a " + int64ToStr(time.Now().Unix()-1))
	if got := model.SetGet("ut-cmd-set"); len(got) != 2 {
		t.Fatalf("SetValueExpire 过期后 SetGet = %v, want 2 个元素", got)
	}

	CommandDo("SetDel ut-cmd-set")
	if got := model.SetGet("ut-cmd-set"); len(got) != 0 {
		t.Fatalf("SetDel 后 SetGet 应为空, 实际 %v", got)
	}

	// 参数不足/未知命令不应 panic
	for _, cmd := range []string{"", "SetAdd", "SetAdd k", "SetAddExpire k v", "SetValueExpire", "SetDel", "SetDelValue k", "Unknown x y"} {
		CommandDo(cmd)
	}
}

func TestCommandDoKVCommands(t *testing.T) {
	ensureModelInit()

	CommandDo("KVAdd ut-cmd-kv v1")
	if ok, v := model.KVGet("ut-cmd-kv"); !ok || v != "v1" {
		t.Fatalf("KVAdd 回放后 KVGet = %v,%q", ok, v)
	}

	CommandDo("KVAddExpire ut-cmd-kv v2 " + int64ToStr(time.Now().Unix()+3600))
	if ok, v := model.KVGet("ut-cmd-kv"); !ok || v != "v2" {
		t.Fatalf("KVAddExpire 回放后 KVGet = %v,%q", ok, v)
	}

	CommandDo("KVExpire ut-cmd-kv " + int64ToStr(time.Now().Unix()+7200))

	CommandDo("KVDel ut-cmd-kv")
	if ok, _ := model.KVGet("ut-cmd-kv"); ok {
		t.Fatalf("KVDel 后 KVGet 应为 false")
	}

	for _, cmd := range []string{"KVAdd", "KVAddExpire k v", "KVExpire", "KVDel", "KVGet k"} {
		CommandDo(cmd)
	}
}

func TestLogDataToMemory(t *testing.T) {
	t.Chdir(t.TempDir())
	ensureModelInit()

	content := "1&127.0.0.1:1&KVAdd ut-log-kv v\n" +
		"2&127.0.0.1:1&SetAdd ut-log-set a,b\n" +
		"3&127.0.0.1:1&SetAddExpire ut-log-set a " + int64ToStr(time.Now().Unix()+3600) + "\n"
	if err := os.WriteFile("log.data", []byte(content), 0666); err != nil {
		t.Fatalf("写 log.data 失败: %v", err)
	}

	LogDataToMemory()

	if ok, v := model.KVGet("ut-log-kv"); !ok || v != "v" {
		t.Fatalf("回放后 KVGet = %v,%q, want true,v", ok, v)
	}
	if got := model.SetGet("ut-log-set"); len(got) != 2 {
		t.Fatalf("回放后 SetGet = %v, want 2 个元素", got)
	}
	if raft.Index != 3 {
		t.Fatalf("回放后 raft.Index = %d, want 3", raft.Index)
	}
}

func TestLogDataToMemoryCreatesFile(t *testing.T) {
	// 注意：LogDataToMemory 在文件不存在时 os.Create 后没有 Close（句柄泄漏），
	// Windows 上会让 t.TempDir 的 RemoveAll 清理失败，所以这里手工建目录并忽略清理错误。
	dir, err := os.MkdirTemp("", "service-table-logdata-*")
	if err != nil {
		t.Fatalf("创建临时目录失败: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Chdir(dir)
	ensureModelInit()

	LogDataToMemory()
	if _, err := os.Stat("log.data"); err != nil {
		t.Fatalf("log.data 不存在时应被创建: %v", err)
	}
}

func TestInitRaft(t *testing.T) {
	ensureModelInit()
	conf.Arg.Cluster = &conf.Cluster{
		Open:        false,
		MyAddr:      "127.0.0.1:12221",
		InitCluster: "127.0.0.1:12221;127.0.0.1:12222",
	}
	InitRaft()

	if raft.MyAddr != "127.0.0.1:12221" {
		t.Fatalf("raft.MyAddr = %q", raft.MyAddr)
	}
	if len(raft.Cluster) != 2 || raft.Cluster[1] != "127.0.0.1:12222" {
		t.Fatalf("raft.Cluster = %v", raft.Cluster)
	}
	if raft.IsCluster {
		t.Fatalf("raft.IsCluster 应为 false")
	}
	if model.SetData == nil || model.KVData == nil {
		t.Fatalf("InitRaft 后内存表应已初始化")
	}
}

func int64ToStr(v int64) string {
	return strconv.FormatInt(v, 10)
}
