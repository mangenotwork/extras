package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mangenotwork/extras/apps/ServiceTable/model"
)

type httpOut struct {
	Code      int             `json:"code"`
	Timestamp int64           `json:"timestamp"`
	Msg       string          `json:"msg"`
	Data      json.RawMessage `json:"data"`
}

func parseOut(t *testing.T, rec *httptest.ResponseRecorder) httpOut {
	t.Helper()
	var out httpOut
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是合法 JSON: %v, body=%q", err, rec.Body.String())
	}
	if out.Code != 0 || out.Msg != "succeed" {
		t.Fatalf("信封异常: code=%d msg=%q", out.Code, out.Msg)
	}
	return out
}

func get(path string, query string) *http.Request {
	target := path
	if query != "" {
		target += "?" + query
	}
	return httptest.NewRequest(http.MethodGet, target, nil)
}

func call(fn func(http.ResponseWriter, *http.Request), target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	fn(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func uniqKey(prefix string) string {
	return prefix + "-" + time.Now().Format("150405.000000000")
}

func TestHelloHandler(t *testing.T) {
	rec := call(Hello, "/")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Hello") {
		t.Fatalf("Hello status=%d body=%q", rec.Code, rec.Body.String())
	}
}

func TestSetHandlers(t *testing.T) {
	t.Chdir(t.TempDir()) // SetAddAt/SetDelAt/SetValueExpireAt 等会写 log.data
	model.InitSetData()
	model.InitMapData()

	key := uniqKey("ut-h-set")

	// /set/add
	rec := call(SetAdd, "/set/add?key="+key+"&values=a,b,")
	parseOut(t, rec)

	// /set/get
	rec = call(SetGet, "/set/get?key="+key)
	out := parseOut(t, rec)
	var list []string
	if err := json.Unmarshal(out.Data, &list); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("SetGet = %v, want 2 个元素", list)
	}

	// 缺 key 的 /set/get 返回空数组
	rec = call(SetGet, "/set/get")
	out = parseOut(t, rec)
	if err := json.Unmarshal(out.Data, &list); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("缺 key 时应返回空数组, 实际 %v", list)
	}

	// /set/valueExpire 指定过期时间（过去时间 -> 立即过期）
	rec = call(SetValueExpire, "/set/valueExpire?key="+key+"&value=a&time="+strconvNow(-100))
	out = parseOut(t, rec)
	var rse int
	if err := json.Unmarshal(out.Data, &rse); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if rse != 1 {
		t.Fatalf("SetValueExpire 返回 %d, want 1", rse)
	}
	rec = call(SetGet, "/set/get?key="+key)
	out = parseOut(t, rec)
	if err := json.Unmarshal(out.Data, &list); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if len(list) != 1 || list[0] != "b" {
		t.Fatalf("过期后 SetGet = %v, want [b]", list)
	}

	// /set/value 删除集合元素（已存在返回 1）
	rec = call(SetDelValue, "/set/value?key="+key+"&value=b")
	out = parseOut(t, rec)
	if err := json.Unmarshal(out.Data, &rse); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if rse != 1 {
		t.Fatalf("SetDelValue 返回 %d, want 1", rse)
	}

	// /set/addExpire
	rec = call(SetAddExpire, "/set/addExpire?key="+key+"&value=x&time="+strconvNow(3600))
	parseOut(t, rec)
	rec = call(SetGet, "/set/get?key="+key)
	out = parseOut(t, rec)
	if err := json.Unmarshal(out.Data, &list); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if len(list) != 1 || list[0] != "x" {
		t.Fatalf("SetAddExpire 后 SetGet = %v, want [x]", list)
	}

	// /set/del：当前 SetDelAt 双重删除，返回值恒为 0（疑似缺陷）
	rec = call(SetDel, "/set/del?key="+key)
	out = parseOut(t, rec)
	if err := json.Unmarshal(out.Data, &rse); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if rse != 0 {
		t.Fatalf("SetDel 当前实现返回 %d, 快照预期 0（双重删除缺陷）", rse)
	}
	if got := model.SetGet(key); len(got) != 0 {
		t.Fatalf("SetDel 后集合应被删除, 实际 %v", got)
	}

	// 删除不存在的 key 返回 0
	rec = call(SetDel, "/set/del?key=missing-"+key)
	out = parseOut(t, rec)
	if err := json.Unmarshal(out.Data, &rse); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if rse != 0 {
		t.Fatalf("SetDel 不存在 key 返回 %d, want 0", rse)
	}
}

func TestKeyHandlers(t *testing.T) {
	t.Chdir(t.TempDir())
	model.InitSetData()
	model.InitMapData()

	key := uniqKey("ut-h-key")
	call(SetAdd, "/set/add?key="+key+"&values=v")
	call(KVAdd, "/kv/add?key="+key+"-kv&value=v")

	// /key/has
	rec := call(KeyHas, "/key/has?key="+key)
	out := parseOut(t, rec)
	var has bool
	if err := json.Unmarshal(out.Data, &has); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if !has {
		t.Fatalf("KeyHas(%q) = false, want true", key)
	}

	// /key/has 不存在的 key
	rec = call(KeyHas, "/key/has?key=missing-"+key)
	out = parseOut(t, rec)
	if err := json.Unmarshal(out.Data, &has); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if has {
		t.Fatalf("KeyHas 不存在 key = true, want false")
	}

	// /key/like
	rec = call(KeyLike, "/key/like?key="+key)
	out = parseOut(t, rec)
	var like []map[string]string
	if err := json.Unmarshal(out.Data, &like); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if len(like) == 0 {
		t.Fatalf("KeyLike(%q) 应至少命中自身", key)
	}

	// /key/all
	rec = call(KeyAll, "/key/all")
	out = parseOut(t, rec)
	var all []map[string]string
	if err := json.Unmarshal(out.Data, &all); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	found := false
	for _, v := range all {
		if v["key"] == key {
			found = true
		}
	}
	if !found {
		t.Fatalf("KeyAll 结果应包含 %q", key)
	}
}

func TestKVHandlers(t *testing.T) {
	t.Chdir(t.TempDir())
	model.InitSetData()
	model.InitMapData()

	key := uniqKey("ut-h-kv")

	// /kv/add + /kv/get
	call(KVAdd, "/kv/add?key="+key+"&value=v1")
	rec := call(KVGet, "/kv/get?key="+key)
	out := parseOut(t, rec)
	var value string
	if err := json.Unmarshal(out.Data, &value); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if value != "v1" {
		t.Fatalf("KVGet = %q, want v1", value)
	}

	// /kv/get 不存在 -> 固定文案
	rec = call(KVGet, "/kv/get?key=missing-"+key)
	out = parseOut(t, rec)
	if err := json.Unmarshal(out.Data, &value); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if value != "没有这个key的数据" {
		t.Fatalf("KVGet 不存在 key = %q", value)
	}

	// /kv/addExpire 未来时间 + get
	call(KVAddExpire, "/kv/addExpire?key="+key+"&value=v2&expire="+strconvNow(3600))
	rec = call(KVGet, "/kv/get?key="+key)
	out = parseOut(t, rec)
	if err := json.Unmarshal(out.Data, &value); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if value != "v2" {
		t.Fatalf("KVAddExpire 后 KVGet = %q, want v2", value)
	}

	// /kv/expire 已存在返回 1，不存在返回 0
	rec = call(KVExpire, "/kv/expire?key="+key+"&expire="+strconvNow(7200))
	out = parseOut(t, rec)
	var rse int
	if err := json.Unmarshal(out.Data, &rse); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if rse != 1 {
		t.Fatalf("KVExpire 返回 %d, want 1", rse)
	}
	rec = call(KVExpire, "/kv/expire?key=missing-"+key+"&expire=100")
	out = parseOut(t, rec)
	if err := json.Unmarshal(out.Data, &rse); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if rse != 0 {
		t.Fatalf("KVExpire 不存在 key 返回 %d, want 0", rse)
	}

	// /kv/del
	rec = call(KVDel, "/kv/del?key="+key)
	out = parseOut(t, rec)
	if err := json.Unmarshal(out.Data, &rse); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if rse != 1 {
		t.Fatalf("KVDel 返回 %d, want 1", rse)
	}

	// 过期后 /kv/get 应返回固定文案
	call(KVAddExpire, "/kv/addExpire?key="+key+"-exp&value=v3&expire="+strconvNow(-100))
	rec = call(KVGet, "/kv/get?key="+key+"-exp")
	out = parseOut(t, rec)
	if err := json.Unmarshal(out.Data, &value); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if value != "没有这个key的数据" {
		t.Fatalf("过期数据 KVGet = %q, want 固定文案", value)
	}
}

func strconvNow(offset int64) string {
	return strconv.FormatInt(time.Now().Unix()+offset, 10)
}
