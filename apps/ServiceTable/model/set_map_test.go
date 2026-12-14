package model

import (
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

var initOnce sync.Once

func ensureInit() {
	initOnce.Do(func() {
		InitSetData()
		InitMapData()
	})
}

func TestSetAddGetDel(t *testing.T) {
	ensureInit()
	key := "ut-set-add"
	SetAdd(key, []string{"a", "b", "a"}) // 重复元素应幂等
	got := SetGet(key)
	if len(got) != 2 {
		t.Fatalf("SetGet = %v, want 2 个元素", got)
	}
	// set 的 All 不保证顺序，按集合语义断言
	m := map[string]bool{got[0]: true, got[1]: true}
	if !m["a"] || !m["b"] {
		t.Fatalf("SetGet = %v, want a/b", got)
	}

	if rse := SetDel(key); rse != 1 {
		t.Fatalf("SetDel 已存在集合应返回 1, 实际 %d", rse)
	}
	if rse := SetDel(key); rse != 0 {
		t.Fatalf("SetDel 不存在集合应返回 0, 实际 %d", rse)
	}
	if got := SetGet(key); len(got) != 0 {
		t.Fatalf("删除后 SetGet 应为空, 实际 %v", got)
	}
}

func TestSetGetMissing(t *testing.T) {
	ensureInit()
	if got := SetGet("ut-set-missing"); got == nil || len(got) != 0 {
		t.Fatalf("不存在的集合应返回空切片(非 nil), 实际 %#v", got)
	}
}

func TestSetAddExpireVisibility(t *testing.T) {
	ensureInit()
	key := "ut-set-expire"
	future := time.Now().Unix() + 3600
	past := time.Now().Unix() - 100
	SetAddExpire(key, "v-future", future)
	SetAddExpire(key, "v-past", past)

	got := SetGet(key)
	if len(got) != 1 || got[0] != "v-future" {
		t.Fatalf("SetGet = %v, want [v-future]（过期元素应被过滤并删除）", got)
	}
	// 已过期元素在 All 中应被删除
	if _, ok := SetData[key].expire["v-past"]; ok {
		t.Fatalf("过期元素 v-past 应被删除")
	}
}

func TestSetValueExpire(t *testing.T) {
	ensureInit()
	key := "ut-set-value-expire"
	SetAdd(key, []string{"a", "b"})

	if rse := SetValueExpire(key, "a", time.Now().Unix()-1); rse != 1 {
		t.Fatalf("SetValueExpire 已存在元素应返回 1, 实际 %d", rse)
	}
	if got := SetGet(key); len(got) != 1 || got[0] != "b" {
		t.Fatalf("过期后 SetGet = %v, want [b]", got)
	}
	if rse := SetValueExpire("ut-set-value-expire-missing", "a", 100); rse != 0 {
		t.Fatalf("不存在的集合应返回 0, 实际 %d", rse)
	}
	if rse := SetValueExpire(key, "not-exist", 100); rse != 0 {
		t.Fatalf("不存在的元素应返回 0, 实际 %d", rse)
	}
}

func TestSetDelValue(t *testing.T) {
	ensureInit()
	key := "ut-set-del-value"
	SetAdd(key, []string{"a", "b"})

	if rse := SetDelValue(key, "a"); rse != 1 {
		t.Fatalf("SetDelValue 已存在元素应返回 1, 实际 %d", rse)
	}
	if got := SetGet(key); len(got) != 1 || got[0] != "b" {
		t.Fatalf("SetGet = %v, want [b]", got)
	}
	// 当前实现只要 key 存在就返回 1（即使 value 不存在）——记录可疑行为
	if rse := SetDelValue(key, "not-exist"); rse != 1 {
		t.Fatalf("当前实现删除不存在的元素返回 %d，快照预期 1（疑似缺陷）", rse)
	}
	if rse := SetDelValue("ut-set-del-value-missing", "a"); rse != 0 {
		t.Fatalf("不存在的集合应返回 0, 实际 %d", rse)
	}
}

func TestSetExpireMethod(t *testing.T) {
	ensureInit()
	s := newSet()
	s.Add("x")
	if s.Has("x") != true {
		t.Fatalf("Has(x) 应为 true")
	}
	if s.Has("y") {
		t.Fatalf("Has(y) 应为 false")
	}
	if rse := s.Expire("x", 100); rse != 1 {
		t.Fatalf("Expire 已存在元素应返回 1")
	}
	if rse := s.Expire("y", 100); rse != 0 {
		t.Fatalf("Expire 不存在元素应返回 0")
	}
	s.Delete("x")
	if s.Has("x") {
		t.Fatalf("Delete 后 Has(x) 应为 false")
	}
}

// SetAddAt/SetDelAt/SetAddExpireAt/SetValueExpireAt/SetDelValueAt 会写 log.data，
// 用 t.Chdir 到临时目录后断言文件内容。
func TestSetAtFunctions(t *testing.T) {
	t.Chdir(t.TempDir())
	ensureInit()

	key := "ut-set-at"
	SetAddAt(key, []string{"a", "b"})
	SetAddExpireAt("ut-set-at-exp", "v", time.Now().Unix()+3600)
	SetValueExpireAt(key, "a", time.Now().Unix()+3600)
	if rse := SetDelValueAt(key, "b"); rse != 1 {
		t.Fatalf("SetDelValueAt = %d, want 1", rse)
	}
	// SetDelAt 当前实现调用两次 SetDel，返回值恒为 0（疑似缺陷）
	if rse := SetDelAt(key); rse != 0 {
		t.Fatalf("SetDelAt 当前实现返回 %d，快照预期 0（双重删除缺陷）", rse)
	}
	if _, ok := SetData[key]; ok {
		t.Fatalf("SetDelAt 后集合应被删除")
	}

	content := readFile(t, "log.data")
	checks := []string{
		"SetAdd ut-set-at a,b",
		"SetAddExpire ut-set-at-exp v",
		"SetValueExpire ut-set-at a",
		"SetDelValue ut-set-at b",
		"SetDel ut-set-at",
	}
	for _, want := range checks {
		if !strings.Contains(content, want) {
			t.Fatalf("log.data 应包含 %q，实际内容:\n%s", want, content)
		}
	}
}

func TestKVAddGetUpdate(t *testing.T) {
	ensureInit()
	key := "ut-kv-add"
	KVAdd(key, "v1")
	ok, value := KVGet(key)
	if !ok || value != "v1" {
		t.Fatalf("KVGet = %v,%q, want true,v1", ok, value)
	}
	KVAdd(key, "v2")
	if ok, value := KVGet(key); !ok || value != "v2" {
		t.Fatalf("覆盖后 KVGet = %v,%q, want true,v2", ok, value)
	}
	if ok, value := KVGet("ut-kv-missing"); ok || value != "" {
		t.Fatalf("不存在的 key 应返回 false,\"\"，实际 %v,%q", ok, value)
	}
}

func TestKVExpire(t *testing.T) {
	t.Chdir(t.TempDir()) // 过期读取会触发 KVDelAt 写 log.data，避免污染仓库
	ensureInit()
	key := "ut-kv-expire"
	KVAddExpire(key, "v", time.Now().Unix()+3600)
	if ok, value := KVGet(key); !ok || value != "v" {
		t.Fatalf("未过期 KVGet = %v,%q", ok, value)
	}
	if rse := KVExpire(key, time.Now().Unix()-1); rse != 1 {
		t.Fatalf("KVExpire 已存在 key 应返回 1, 实际 %d", rse)
	}
	if ok, _ := KVGet(key); ok {
		t.Fatalf("过期后 KVGet 应为 false")
	}
	// 过期读取会触发 KVDelAt 写入 log.data；KVGet 后 key 应被删除。
	if rse := KVExpire("ut-kv-expire-missing", 100); rse != 0 {
		t.Fatalf("KVExpire 不存在的 key 应返回 0, 实际 %d", rse)
	}
}

func TestKVDel(t *testing.T) {
	ensureInit()
	key := "ut-kv-del"
	KVAdd(key, "v")
	if rse := KVDel(key); rse != 1 {
		t.Fatalf("KVDel 已存在 key 应返回 1, 实际 %d", rse)
	}
	if rse := KVDel(key); rse != 0 {
		t.Fatalf("KVDel 不存在 key 应返回 0, 实际 %d", rse)
	}
	if ok, _ := KVGet(key); ok {
		t.Fatalf("删除后 KVGet 应为 false")
	}
}

func TestKVAtFunctions(t *testing.T) {
	t.Chdir(t.TempDir())
	ensureInit()

	KVAddAt("ut-kv-at", "v")
	KVAddExpireAt("ut-kv-at-exp", "v2", time.Now().Unix()+3600)
	if rse := KVExpireAt("ut-kv-at", time.Now().Unix()+7200); rse != 1 {
		t.Fatalf("KVExpireAt = %d, want 1", rse)
	}
	if rse := KVDelAt("ut-kv-at-exp"); rse != 1 {
		t.Fatalf("KVDelAt = %d, want 1", rse)
	}

	content := readFile(t, "log.data")
	for _, want := range []string{
		"KVAdd ut-kv-at v",
		"KVAddExpire ut-kv-at-exp v2",
		"KVExpire ut-kv-at",
		"KVDel ut-kv-at-exp",
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("log.data 应包含 %q，实际:\n%s", want, content)
		}
	}
}

// KVGet 读到过期数据时会调用 KVDelAt 写 log.data。
func TestKVGetExpiredWritesLog(t *testing.T) {
	t.Chdir(t.TempDir())
	ensureInit()
	key := "ut-kv-expired-get"
	KVAddExpire(key, "v", time.Now().Unix()-1)
	if ok, _ := KVGet(key); ok {
		t.Fatalf("过期数据应返回 false")
	}
	if content := readFile(t, "log.data"); !strings.Contains(content, "KVDel "+key) {
		t.Fatalf("过期读取应写 KVDel 日志，实际:\n%s", content)
	}
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		// log.data 由生产者按需创建，不存在时按空内容处理
		if os.IsNotExist(err) {
			return ""
		}
		t.Fatalf("读取 %s 失败: %v", name, err)
	}
	return string(b)
}

func TestSetDataExpireDirect(t *testing.T) {
	ensureInit()
	// 直接构造 set，验证 All 的过期清理
	s := newSet()
	s.AddExpire("expired", time.Now().Unix()-10)
	s.AddExpire("alive", time.Now().Unix()+100)
	s.Add("permanent")
	all := s.All()
	if len(all) != 2 {
		t.Fatalf("All 应只返回未过期永久/存活元素，实际 %v", all)
	}
	for _, v := range all {
		if v == "expired" {
			t.Fatalf("All 不应返回已过期元素")
		}
	}
}
