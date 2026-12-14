package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mangenotwork/extras/apps/BlockWord/service"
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
	if out.Code != 0 {
		t.Fatalf("code = %d, want 0, msg=%q", out.Code, out.Msg)
	}
	if out.Msg != "succeed" {
		t.Fatalf("msg = %q, want succeed", out.Msg)
	}
	return out
}

func newReq(method, target, body string) *http.Request {
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, target, nil)
	} else {
		r = httptest.NewRequest(method, target, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	return r
}

func TestHello(t *testing.T) {
	rec := httptest.NewRecorder()
	Hello(rec, newReq(http.MethodGet, "/", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Hello") {
		t.Fatalf("响应体应包含 Hello, body=%q", rec.Body.String())
	}
}

func TestDoEmptyBody(t *testing.T) {
	rec := httptest.NewRecorder()
	Do(rec, newReq(http.MethodPost, "/v1/do", ""))

	out := parseOut(t, rec)
	var data struct {
		Str  string `json:"str"`
		Sub  string `json:"sub"`
		Time string `json:"time"`
	}
	if err := json.Unmarshal(out.Data, &data); err != nil {
		t.Fatalf("data 反序列化失败: %v, raw=%s", err, out.Data)
	}
	if data.Str != "" {
		t.Fatalf("空 body 时 str 应为空，实际 %q", data.Str)
	}
	if data.Time == "" {
		t.Fatalf("time 不应为空")
	}
}

func TestDoJsonBody(t *testing.T) {
	rec := httptest.NewRecorder()
	Do(rec, newReq(http.MethodPost, "/v1/do", `{"str":"包含坏词的文本","sub":"?"}`))

	out := parseOut(t, rec)
	var data struct {
		Str  string `json:"str"`
		Sub  string `json:"sub"`
		Time string `json:"time"`
	}
	if err := json.Unmarshal(out.Data, &data); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	// GetJsonParam 会把 JSON body 写入 params，str/sub 原样回显（当前三棵树上无匹配词，不替换）
	if data.Str != "包含坏词的文本" {
		t.Fatalf("str = %q, want %q", data.Str, "包含坏词的文本")
	}
	if data.Sub != "?" {
		t.Fatalf("sub = %q, want ?", data.Sub)
	}
}

func TestIsHaveGET(t *testing.T) {
	// 直接操作内存前缀树，避免依赖 redis；测试结束后清理
	service.BlockWorkTrie.Add("坏词测试甲")
	defer func() { _ = service.BlockWorkTrie.RemoveWord("坏词测试甲") }()

	cases := []struct {
		name   string
		target string
		want   bool
	}{
		{"命中", "/v1/ishave?str=" + "xx坏词测试甲yy", true},
		{"未命中", "/v1/ishave?str=干净内容", false},
		{"缺参数", "/v1/ishave", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			IsHave(rec, newReq(http.MethodGet, c.target, ""))
			out := parseOut(t, rec)
			var got bool
			if err := json.Unmarshal(out.Data, &got); err != nil {
				t.Fatalf("data 反序列化失败: %v, raw=%s", err, out.Data)
			}
			if got != c.want {
				t.Fatalf("IsHave = %v, want %v", got, c.want)
			}
		})
	}
}

func TestIsHavePOST(t *testing.T) {
	service.BlockWorkTrie.Add("坏词测试乙")
	defer func() { _ = service.BlockWorkTrie.RemoveWord("坏词测试乙") }()

	rec := httptest.NewRecorder()
	IsHave(rec, newReq(http.MethodPost, "/v1/ishave", `{"str":"xx坏词测试乙yy"}`))
	out := parseOut(t, rec)
	var got bool
	if err := json.Unmarshal(out.Data, &got); err != nil {
		t.Fatalf("data 反序列化失败: %v, raw=%s", err, out.Data)
	}
	if !got {
		t.Fatalf("POST 应命中屏蔽词")
	}

	// 非法 JSON 被忽略，按空串处理
	rec = httptest.NewRecorder()
	IsHave(rec, newReq(http.MethodPost, "/v1/ishave", "not-json"))
	out = parseOut(t, rec)
	if err := json.Unmarshal(out.Data, &got); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if got {
		t.Fatalf("非法 JSON 应按空串处理，返回 false")
	}
}

func TestIsHaveListGET(t *testing.T) {
	service.BlockWorkTrie.Add("坏甲")
	service.BlockWorkTrie.Add("坏乙")
	defer func() {
		_ = service.BlockWorkTrie.RemoveWord("坏甲")
		_ = service.BlockWorkTrie.RemoveWord("坏乙")
	}()

	rec := httptest.NewRecorder()
	IsHaveList(rec, newReq(http.MethodGet, "/v1/ishave/list?str=坏甲x坏乙", ""))
	out := parseOut(t, rec)
	var list []string
	if err := json.Unmarshal(out.Data, &list); err != nil {
		t.Fatalf("data 反序列化失败: %v, raw=%s", err, out.Data)
	}
	if len(list) != 2 || list[0] != "坏甲" || list[1] != "坏乙" {
		t.Fatalf("IsHaveList = %v, want [坏甲 坏乙]", list)
	}

	// 无命中 -> 空数组
	rec = httptest.NewRecorder()
	IsHaveList(rec, newReq(http.MethodGet, "/v1/ishave/list?str=干净内容", ""))
	out = parseOut(t, rec)
	if err := json.Unmarshal(out.Data, &list); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("无命中应返回空数组, 实际 %v", list)
	}
}

func TestIsHaveListPOST(t *testing.T) {
	service.BlockWorkTrie.Add("坏丙")
	defer func() { _ = service.BlockWorkTrie.RemoveWord("坏丙") }()

	rec := httptest.NewRecorder()
	IsHaveList(rec, newReq(http.MethodPost, "/v1/ishave/list", `{"str":"有坏丙"}`))
	out := parseOut(t, rec)
	var list []string
	if err := json.Unmarshal(out.Data, &list); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if len(list) != 1 || list[0] != "坏丙" {
		t.Fatalf("IsHaveList POST = %v, want [坏丙]", list)
	}
}

// Add/Del/List/White* 均通过 model.NewWord 访问 redis；本环境 redis 不可达会 panic，显式 skip。
func TestRedisBackedHandlersSkip(t *testing.T) {
	t.Skip("redis 不可达：Add/Del/List/WhiteAdd/WhiteDel/WhiteList 最终调用 conn.RedisConn()，跳过")
}
