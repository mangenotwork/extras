package rediscmd

import (
	"fmt"
	"testing"

	"github.com/mangenotwork/extras/common/conf"
)

// fakeRedisConn 是 redis.Conn 的测试替身, 只按顺序返回预设的 Do 结果.
type fakeRedisConn struct {
	replies []interface{}
	errs    []error
	idx     int
	doCmds  []string
}

func (f *fakeRedisConn) Do(cmd string, args ...interface{}) (interface{}, error) {
	f.doCmds = append(f.doCmds, cmd)
	if f.idx >= len(f.replies) {
		return nil, fmt.Errorf("fake: no more replies")
	}
	r := f.replies[f.idx]
	var err error
	if f.idx < len(f.errs) {
		err = f.errs[f.idx]
	}
	f.idx++
	return r, err
}

func (f *fakeRedisConn) Close() error  { return nil }
func (f *fakeRedisConn) Err() error    { return nil }
func (f *fakeRedisConn) Send(cmd string, args ...interface{}) error {
	return nil
}
func (f *fakeRedisConn) Flush() error                  { return nil }
func (f *fakeRedisConn) Receive() (interface{}, error) { return nil, nil }

// scanReply 构造 redis SCAN 的回复: [cursor, [keys...]]
func scanReply(cursor string, keys ...string) []interface{} {
	list := make([]interface{}, 0, len(keys))
	for _, k := range keys {
		list = append(list, []byte(k))
	}
	return []interface{}{[]byte(cursor), list}
}

func TestFenGeYingHaoOne(t *testing.T) {
	cases := []struct {
		str        string
		matchSplit string
		wantStr    string
		wantLen    int
	}{
		{"user:1:name", "", "user", 3},
		{"user:1:name", "user", "user", 3},
		{"user:1:name", "user:", "user:1", 2},
		{"plain", "", "plain", 1},
		{"a:b", "", "a", 2},
		{":", "", "", 2},
	}
	for _, c := range cases {
		gotStr, gotLen := fenGeYingHaoOne(c.str, c.matchSplit)
		if gotStr != c.wantStr || gotLen != c.wantLen {
			t.Errorf("fenGeYingHaoOne(%q,%q) = (%q,%d), want (%q,%d)",
				c.str, c.matchSplit, gotStr, gotLen, c.wantStr, c.wantLen)
		}
	}
}

// TestAddGetKey 用 fake conn 验证 scan 结果的分组统计逻辑
func TestAddGetKey(t *testing.T) {
	fc := &fakeRedisConn{
		replies: []interface{}{
			scanReply("0", "user:1:name", "user:2:name", "a:b", "plain"),
		},
	}
	ksyList := make(map[string]int)
	got, cursor := addGetKey(ksyList, "*", "", fc, "0")

	if cursor != "0" {
		t.Fatalf("cursor = %q, want 0", cursor)
	}
	if got["plain"] != 0 {
		t.Fatalf("ksyList[plain] = %d, want 0", got["plain"])
	}
	if got["a"] != 1 {
		t.Fatalf("ksyList[a] = %d, want 1", got["a"])
	}
	if got["user"] != 2 {
		t.Fatalf("ksyList[user] = %d, want 2", got["user"])
	}
	if len(fc.doCmds) != 1 || fc.doCmds[0] != "scan" {
		t.Fatalf("redis Do calls = %v, want [scan]", fc.doCmds)
	}
}

// matchValue 中的 ":" 个数决定 key 是否直接进入集合
func TestAddGetKeyWithColonInMatch(t *testing.T) {
	fc := &fakeRedisConn{
		replies: []interface{}{
			scanReply("7", "user:1:name", "x:y"),
		},
	}
	ksyList := make(map[string]int)
	got, cursor := addGetKey(ksyList, "*user:*", "", fc, "0")
	if cursor != "7" {
		t.Fatalf("cursor = %q, want 7", cursor)
	}
	// "*user:*" 含 1 个 ":", user:1:name 含 2 个 -> 归组到 user
	if got["user"] != 1 {
		t.Fatalf("ksyList = %v, want user=1", got)
	}
}

func TestAddSearchKey(t *testing.T) {
	fc := &fakeRedisConn{
		replies: []interface{}{
			scanReply("0", "k1", "k2"),
		},
	}
	ksyList := make(map[string]int)
	got, cursor := addSearchKey(ksyList, "*", fc, "0")
	if cursor != "0" {
		t.Fatalf("cursor = %q, want 0", cursor)
	}
	if len(got) != 2 || got["k1"] != 0 || got["k2"] != 0 {
		t.Fatalf("addSearchKey = %v, want k1=0 k2=0", got)
	}
}

func TestGetAllKey(t *testing.T) {
	fc := &fakeRedisConn{
		replies: []interface{}{
			scanReply("3", "a", "b", "c"),
		},
	}
	keys, cursor := getAllKey(fc, "0")
	if cursor != "3" {
		t.Fatalf("cursor = %q, want 3", cursor)
	}
	if len(keys) != 3 {
		t.Fatalf("keys = %v, want 3 items", keys)
	}
}

// panic 前的 redis 连接失败: SetDialog 不可达时 RedisConn 会 panic
func TestRedisConnWithoutConfigPanics(t *testing.T) {
	old := conf.Arg.Redis
	t.Cleanup(func() { conf.Arg.Redis = old })
	conf.Arg.Redis = nil

	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("GetKeyType without redis config expected panic, got none")
		}
	}()
	// RedisConn() -> newRedisClient 解引用 nil 配置, 必然 panic
	_ = GetKeyType("k")
}

// TestRediscmdRequiresRedis 说明: 绝大多数 rediscmd 函数都直接依赖 redis 连接,
// 本环境 Redis 不可达, 因此跳过它们的调用测试, 只覆盖上面的纯逻辑拼装函数.
func TestRediscmdRequiresRedis(t *testing.T) {
	t.Skip("rediscmd command functions (HGETALL/SET/LPUSH/ZADD/GetALLKeys...) require a live Redis; only pure helpers are covered in this environment")
}
