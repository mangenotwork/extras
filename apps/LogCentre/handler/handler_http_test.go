package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mangenotwork/extras/common/boltdb"
)

type httpOut struct {
	Code      int             `json:"code"`
	Timestamp int64           `json:"timestamp"`
	Msg       string          `json:"msg"`
	Data      json.RawMessage `json:"data"`
}

func call(fn func(http.ResponseWriter, *http.Request), target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	fn(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func parseOut(t *testing.T, rec *httptest.ResponseRecorder) httpOut {
	t.Helper()
	var out httpOut
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是合法 JSON: %v, body=%q", err, rec.Body.String())
	}
	return out
}

func parseSucceed(t *testing.T, rec *httptest.ResponseRecorder) httpOut {
	t.Helper()
	out := parseOut(t, rec)
	if out.Code != 0 || out.Msg != "succeed" {
		t.Fatalf("信封异常: code=%d msg=%q", out.Code, out.Msg)
	}
	return out
}

func seedDB(t *testing.T, table string, entries map[string]string) {
	t.Helper()
	bo, err := boltdb.NewBoltDB(BoltdbFileName)
	if err != nil {
		t.Fatalf("创建 data.db 失败: %v", err)
	}
	defer bo.Close()
	if err := bo.CreateTable(table); err != nil {
		t.Fatalf("建表失败: %v", err)
	}
	for k, v := range entries {
		if err := bo.Insert(table, k, v); err != nil {
			t.Fatalf("插入数据失败: %v", err)
		}
	}
}

func TestHello(t *testing.T) {
	rec := call(Hello, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func TestGetLogTable(t *testing.T) {
	t.Chdir(t.TempDir())
	seedDB(t, "ut-log-table", map[string]string{"1700000000": `{"app_name":"ut-log-table"}`})

	rec := call(GetLogTable, "/table")
	out := parseSucceed(t, rec)
	var tables []string
	if err := json.Unmarshal(out.Data, &tables); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	found := false
	for _, v := range tables {
		if v == "ut-log-table" {
			found = true
		}
	}
	if !found {
		t.Fatalf("table 列表 = %v, 应包含 ut-log-table", tables)
	}
}

func TestGetLogTableEmptyDB(t *testing.T) {
	t.Chdir(t.TempDir())
	rec := call(GetLogTable, "/table")
	out := parseSucceed(t, rec)
	var tables []string
	if err := json.Unmarshal(out.Data, &tables); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if len(tables) != 0 {
		t.Fatalf("空 data.db 应返回空列表, 实际 %v", tables)
	}
}

func TestCheckLogTime(t *testing.T) {
	t.Chdir(t.TempDir())
	table := "ut-check-time"
	seedDB(t, table, map[string]string{
		"1700000000": `{"app_name":"ut-check-time","timestamp":"1700000000"}`,
		"1700000100": `{"app_name":"ut-check-time","timestamp":"1700000100"}`,
		"1600000000": `{"app_name":"ut-check-time","timestamp":"1600000000"}`,
	})

	start := time.Unix(1700000000, 0).Format("2006-01-02 15:04:05")
	end := time.Unix(1700006400, 0).Format("2006-01-02 15:04:05")
	q := url.Values{}
	q.Set("table", table)
	q.Set("start", start)
	q.Set("end", end)
	rec := call(CheckLogTime, "/check/time?"+q.Encode())
	out := parseSucceed(t, rec)
	var data map[string]string
	if err := json.Unmarshal(out.Data, &data); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if len(data) != 2 {
		t.Fatalf("区间内应有 2 条日志, 实际 %d: %v", len(data), data)
	}
	if _, ok := data["1700000000"]; !ok {
		t.Fatalf("区间结果缺少 1700000000")
	}
	if _, ok := data["1600000000"]; ok {
		t.Fatalf("区间结果不应包含区间外数据 1600000000")
	}
}

// 非法时间格式经 utils.Str2Timestamp 回退为负值，区间查询返回空而不报错。
func TestCheckLogTimeInvalidRange(t *testing.T) {
	t.Chdir(t.TempDir())
	table := "ut-check-time-invalid"
	seedDB(t, table, map[string]string{"1700000000": `{}`})

	rec := call(CheckLogTime, "/check/time?table="+table+"&start=bad&end=bad")
	out := parseSucceed(t, rec)
	var data map[string]string
	if err := json.Unmarshal(out.Data, &data); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if len(data) != 0 {
		t.Fatalf("非法时间参数应返回空结果, 实际 %v", data)
	}
}

func TestCheckLogCount(t *testing.T) {
	t.Chdir(t.TempDir())
	table := "ut-check-count"
	seedDB(t, table, map[string]string{
		"1700000000": `{"timestamp":"1700000000"}`,
		"1700000100": `{"timestamp":"1700000100"}`,
		"1700000200": `{"timestamp":"1700000200"}`,
	})

	// SelectFront 的条件是 i > count，因此 count=2 时实际返回 3 条（疑似 off-by-one 缺陷）
	rec := call(CheckLogCount, "/check/count?table="+table+"&count=2")
	out := parseSucceed(t, rec)
	var data map[string]string
	if err := json.Unmarshal(out.Data, &data); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if len(data) != 3 {
		t.Fatalf("count=2 时当前实现返回 %d 条，快照预期 3（SelectFront off-by-one）", len(data))
	}
	if _, ok := data["1700000000"]; !ok {
		t.Fatalf("结果应包含 1700000000")
	}

	// count=0 时返回 1 条
	rec = call(CheckLogCount, "/check/count?table="+table+"&count=0")
	out = parseSucceed(t, rec)
	var data2 map[string]string
	if err := json.Unmarshal(out.Data, &data2); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if len(data2) != 1 {
		t.Fatalf("count=0 时返回 %d 条, 快照预期 1", len(data2))
	}
}

func TestLogDirAndFile(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("logs", 0755); err != nil && !os.IsExist(err) {
		t.Fatalf("创建 logs 目录失败: %v", err)
	}
	content := "log-file-content"
	if err := os.WriteFile(filepath.Join("logs", "app.log"), []byte(content), 0644); err != nil {
		t.Fatalf("写日志文件失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join("logs", "app2.log"), []byte("other"), 0644); err != nil {
		t.Fatalf("写日志文件失败: %v", err)
	}

	// /log/dir 列出文件名（不包含目录自身）
	rec := call(LogDir, "/log/dir")
	out := parseSucceed(t, rec)
	var files []string
	if err := json.Unmarshal(out.Data, &files); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("/log/dir 返回 %v, want 2 个文件", files)
	}

	// /log/file 读取文件内容
	rec = call(LogFile, "/log/file?file=app.log")
	if rec.Code != http.StatusOK {
		t.Fatalf("/log/file status = %d, want 200", rec.Code)
	}
	if rec.Body.String() != content+"\n" {
		t.Fatalf("/log/file body = %q, want %q（OutStaticFile 用 Fprintln 会追加换行）", rec.Body.String(), content+"\n")
	}

	// 文件不存在 -> 404
	rec = call(LogFile, "/log/file?file=missing.log")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("/log/file 不存在文件 status = %d, want 404", rec.Code)
	}
}

func TestLogUpload(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("logs", 0755); err != nil && !os.IsExist(err) {
		t.Fatalf("创建 logs 目录失败: %v", err)
	}
	content := "download-content"
	if err := os.WriteFile(filepath.Join("logs", "download.log"), []byte(content), 0644); err != nil {
		t.Fatalf("写日志文件失败: %v", err)
	}

	rec := call(LogUpload, "/log/upload?file=download.log")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Disposition"); got != "attachment; filename=download.log" {
		t.Fatalf("Content-Disposition = %q", got)
	}
	if rec.Body.String() != content {
		t.Fatalf("body = %q, want %q", rec.Body.String(), content)
	}
}
