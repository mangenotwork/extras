package httpser

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/ioutil"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) HttpOutBody {
	t.Helper()
	var body HttpOutBody
	data, err := ioutil.ReadAll(rec.Body)
	if err != nil {
		t.Fatalf("read body err = %v", err)
	}
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatalf("json unmarshal body %q err = %v", string(data), err)
	}
	return body
}

func TestOutSucceedBody(t *testing.T) {
	rec := httptest.NewRecorder()
	OutSucceedBody(rec, map[string]interface{}{"k": "v"})

	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != BodyJSON {
		t.Fatalf("Content-Type = %q, want %q", ct, BodyJSON)
	}
	body := decodeBody(t, rec)
	if body.Code != 0 {
		t.Fatalf("body.Code = %d, want 0", body.Code)
	}
	if body.Msg != "succeed" {
		t.Fatalf("body.Msg = %q, want succeed", body.Msg)
	}
	if body.Timestamp <= 0 {
		t.Fatalf("body.Timestamp = %d, want > 0", body.Timestamp)
	}
	data, ok := body.Data.(map[string]interface{})
	if !ok || data["k"] != "v" {
		t.Fatalf("body.Data = %v, want map with k=v", body.Data)
	}
}

func TestOutSucceedBodyNilData(t *testing.T) {
	rec := httptest.NewRecorder()
	OutSucceedBody(rec, nil)
	body := decodeBody(t, rec)
	if body.Code != 0 || body.Msg != "succeed" {
		t.Fatalf("body = %+v", body)
	}
}

func TestOutSucceedBodyJsonP(t *testing.T) {
	rec := httptest.NewRecorder()
	OutSucceedBodyJsonP(rec, []string{"a", "b"})

	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != BodyJavaScript {
		t.Fatalf("Content-Type = %q, want %q", ct, BodyJavaScript)
	}
	body := decodeBody(t, rec)
	if body.Code != 0 || body.Msg != "succeed" {
		t.Fatalf("body = %+v", body)
	}
	list, ok := body.Data.([]interface{})
	if !ok || len(list) != 2 {
		t.Fatalf("body.Data = %v, want 2 items", body.Data)
	}
}

func TestOutErrBody(t *testing.T) {
	rec := httptest.NewRecorder()
	OutErrBody(rec, 1001, errors.New("param error"))

	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200 (OutErrBody 不设置状态码)", rec.Code)
	}
	body := decodeBody(t, rec)
	if body.Code != 1001 {
		t.Fatalf("body.Code = %d, want 1001", body.Code)
	}
	if body.Msg != "param error" {
		t.Fatalf("body.Msg = %q, want param error", body.Msg)
	}
	if body.Data != nil {
		t.Fatalf("body.Data = %v, want nil", body.Data)
	}
}

func TestHttpOutBodyJsonStr(t *testing.T) {
	body := &HttpOutBody{Code: 0, Timestamp: 1, Msg: "ok", Data: "d"}
	str, err := body.JsonStr()
	if err != nil {
		t.Fatalf("JsonStr err = %v", err)
	}
	expect := `{"code":0,"timestamp":1,"msg":"ok","data":"d"}`
	if str != expect {
		t.Fatalf("JsonStr = %q, want %q", str, expect)
	}

	// 无法序列化的 data 返回错误
	bad := &HttpOutBody{Data: make(chan int)}
	if _, err := bad.JsonStr(); err == nil {
		t.Fatalf("JsonStr(chan data) expected error, got nil")
	}
}

func TestOut404(t *testing.T) {
	rec := httptest.NewRecorder()
	Out404(rec)
	if rec.Code != 404 {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "404") {
		t.Fatalf("body = %q, want contains 404", rec.Body.String())
	}
}

func TestOutStaticFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "index.html")
	if err := os.WriteFile(path, []byte("<html>hello</html>"), 0644); err != nil {
		t.Fatalf("WriteFile err = %v", err)
	}

	rec := httptest.NewRecorder()
	OutStaticFile(rec, path)
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != BodyHTML {
		t.Fatalf("Content-Type = %q, want %q", ct, BodyHTML)
	}
	if !strings.Contains(rec.Body.String(), "<html>hello</html>") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestOutStaticFileMissing(t *testing.T) {
	rec := httptest.NewRecorder()
	OutStaticFile(rec, filepath.Join(t.TempDir(), "nope.html"))
	if rec.Code != 404 {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestOutPdfAndJPG(t *testing.T) {
	dir := t.TempDir()
	pdfPath := filepath.Join(dir, "a.pdf")
	if err := os.WriteFile(pdfPath, []byte("%PDF-1.4 content"), 0644); err != nil {
		t.Fatalf("WriteFile pdf err = %v", err)
	}
	jpgPath := filepath.Join(dir, "a.jpg")
	if err := os.WriteFile(jpgPath, []byte("jpg-bytes"), 0644); err != nil {
		t.Fatalf("WriteFile jpg err = %v", err)
	}

	rec := httptest.NewRecorder()
	OutPdf(rec, pdfPath)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != BodyPDF {
		t.Fatalf("OutPdf status=%d Content-Type=%q, want 200/%q", rec.Code, rec.Header().Get("Content-Type"), BodyPDF)
	}
	if !strings.Contains(rec.Body.String(), "%PDF-1.4") {
		t.Fatalf("OutPdf body = %q", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	OutJPG(rec, jpgPath)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != BodyJPG {
		t.Fatalf("OutJPG status=%d Content-Type=%q, want 200/%q", rec.Code, rec.Header().Get("Content-Type"), BodyJPG)
	}
	if !strings.Contains(rec.Body.String(), "jpg-bytes") {
		t.Fatalf("OutJPG body = %q", rec.Body.String())
	}

	// 文件不存在 -> 404
	rec = httptest.NewRecorder()
	OutPdf(rec, filepath.Join(dir, "missing.pdf"))
	if rec.Code != 404 {
		t.Fatalf("OutPdf(missing) status = %d, want 404", rec.Code)
	}
	rec = httptest.NewRecorder()
	OutJPG(rec, filepath.Join(dir, "missing.jpg"))
	if rec.Code != 404 {
		t.Fatalf("OutJPG(missing) status = %d, want 404", rec.Code)
	}
}

func TestOutUploadFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "upload.txt")
	// 内容超过 512 字节, 才能让 http.DetectContentType 正确嗅探为 text/plain
	// (实现把完整 512 字节 buffer 传入检测, 短文件会被尾部的 0 字节判成 octet-stream)
	content := []byte(strings.Repeat("a", 600))
	if err := os.WriteFile(path, content, 0644); err != nil {
		t.Fatalf("WriteFile err = %v", err)
	}

	rec := httptest.NewRecorder()
	OutUploadFile(rec, path, "download.txt")

	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	cd := rec.Header().Get("Content-Disposition")
	if !strings.Contains(cd, "attachment; filename=download.txt") {
		t.Fatalf("Content-Disposition = %q", cd)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("Content-Type = %q, want text/plain", ct)
	}
	if rec.Body.String() != string(content) {
		t.Fatalf("body = %q, want %q", rec.Body.String(), string(content))
	}
}

// 短文件(不足 512 字节)时实现把带 0 填充的 buffer 交给 DetectContentType,
// 因此 Content-Type 会退化为 application/octet-stream (真实行为)
func TestOutUploadFileShortFileContentType(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "short.txt")
	if err := os.WriteFile(path, []byte("short"), 0644); err != nil {
		t.Fatalf("WriteFile err = %v", err)
	}
	rec := httptest.NewRecorder()
	OutUploadFile(rec, path, "short.txt")
	if ct := rec.Header().Get("Content-Type"); ct != "application/octet-stream" {
		t.Fatalf("Content-Type = %q, want application/octet-stream", ct)
	}
	if rec.Body.String() != "short" {
		t.Fatalf("body = %q, want short", rec.Body.String())
	}
}

func TestOutUploadFileMissing(t *testing.T) {
	rec := httptest.NewRecorder()
	OutUploadFile(rec, filepath.Join(t.TempDir(), "nope.txt"), "x.txt")
	if rec.Code != 404 {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestGetUrlArgs(t *testing.T) {
	req := httptest.NewRequest("GET", "/path?a=abc&n=42&bad=xyz", nil)
	if got := GetUrlArg(req, "a"); got != "abc" {
		t.Fatalf("GetUrlArg(a) = %q, want abc", got)
	}
	if got := GetUrlArg(req, "missing"); got != "" {
		t.Fatalf("GetUrlArg(missing) = %q, want empty", got)
	}
	if got := GetUrlArgInt(req, "n"); got != 42 {
		t.Fatalf("GetUrlArgInt(n) = %d, want 42", got)
	}
	if got := GetUrlArgInt(req, "bad"); got != 0 {
		t.Fatalf("GetUrlArgInt(bad) = %d, want 0", got)
	}
	if got := GetUrlArgInt64(req, "n"); got != 42 {
		t.Fatalf("GetUrlArgInt64(n) = %d, want 42", got)
	}
	if got := GetUrlArgInt64(req, "missing"); got != 0 {
		t.Fatalf("GetUrlArgInt64(missing) = %d, want 0", got)
	}
}

func TestGetFromArg(t *testing.T) {
	body := strings.NewReader("name=mangenotwork&age=20")
	req := httptest.NewRequest("POST", "/form", body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	if got := GetFromArg(req, "name"); got != "mangenotwork" {
		t.Fatalf("GetFromArg(name) = %q", got)
	}
	if got := GetFromArg(req, "missing"); got != "" {
		t.Fatalf("GetFromArg(missing) = %q, want empty", got)
	}
}

func TestGetJsonParam(t *testing.T) {
	// 实现是 decoder.Decode(&param), 对 *map 入参会顺着指针解出 map 并写入
	var m map[string]interface{}
	req := httptest.NewRequest("POST", "/json", strings.NewReader(`{"a":"b"}`))
	req.Header.Set("Content-Type", "application/json")
	GetJsonParam(req, &m)
	if m == nil {
		t.Fatalf("GetJsonParam did not update caller map")
	}
	if m["a"] != "b" {
		t.Fatalf("GetJsonParam map = %v, want a=b", m)
	}

	// 非法 json 不 panic
	req = httptest.NewRequest("POST", "/json", strings.NewReader(`not-json`))
	GetJsonParam(req, nil)
}

func TestGetFromFile(t *testing.T) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", "upload.txt")
	if err != nil {
		t.Fatalf("CreateFormFile err = %v", err)
	}
	if _, err := part.Write([]byte("file-content")); err != nil {
		t.Fatalf("write part err = %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("mw.Close err = %v", err)
	}

	req := httptest.NewRequest("POST", "/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())

	f, fh, err := GetFromFile(req, "file")
	if err != nil {
		t.Fatalf("GetFromFile err = %v", err)
	}
	defer f.Close()
	if fh.Filename != "upload.txt" {
		t.Fatalf("filename = %q, want upload.txt", fh.Filename)
	}
	data, err := ioutil.ReadAll(f)
	if err != nil {
		t.Fatalf("read uploaded file err = %v", err)
	}
	if string(data) != "file-content" {
		t.Fatalf("uploaded content = %q", string(data))
	}

	// 不存在的字段 -> 错误
	req = httptest.NewRequest("POST", "/upload", strings.NewReader(""))
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if _, _, err := GetFromFile(req, "nope"); err == nil {
		t.Fatalf("GetFromFile(nope) expected error, got nil")
	}
}

func TestGetCookie(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("Cookie", "session=abc123")

	c, err := GetCookie(req, "session")
	if err != nil {
		t.Fatalf("GetCookie err = %v", err)
	}
	if c.Value != "abc123" {
		t.Fatalf("cookie value = %q, want abc123", c.Value)
	}
	if got := GetCookieVal(req, "session"); got != "abc123" {
		t.Fatalf("GetCookieVal = %q, want abc123", got)
	}
	if got := GetCookieVal(req, "missing"); got != "" {
		t.Fatalf("GetCookieVal(missing) = %q, want empty", got)
	}
	if _, err := GetCookie(req, "missing"); err == nil {
		t.Fatalf("GetCookie(missing) expected error, got nil")
	}
}

func TestSetCookie(t *testing.T) {
	rec := httptest.NewRecorder()
	SetCookie(rec, "k", "a b&c", 3600)
	headers := rec.Header()["Set-Cookie"]
	if len(headers) != 1 {
		t.Fatalf("Set-Cookie headers = %v, want 1", headers)
	}
	h := headers[0]
	if !strings.Contains(h, "k=") {
		t.Fatalf("Set-Cookie = %q, want contains k=", h)
	}
	if !strings.Contains(h, "Path=/") {
		t.Fatalf("Set-Cookie = %q, want Path=/", h)
	}
	if !strings.Contains(h, "HttpOnly") {
		t.Fatalf("Set-Cookie = %q, want HttpOnly", h)
	}
	// value 做了 url.QueryEscape
	if !strings.Contains(h, "a+b%26c") {
		t.Fatalf("Set-Cookie = %q, want escaped value a+b%%26c", h)
	}
	if !strings.Contains(h, "Max-Age=0") {
		t.Fatalf("Set-Cookie = %q, want Max-Age=0 (http.Cookie MaxAge<0)", h)
	}
}

func TestSetCookieMap(t *testing.T) {
	rec := httptest.NewRecorder()
	SetCookieMap(rec, map[string]string{"a": "1", "b": "2"}, 60)
	headers := rec.Header()["Set-Cookie"]
	if len(headers) != 2 {
		t.Fatalf("Set-Cookie headers = %v, want 2", headers)
	}
}

func TestGetHeader(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-Custom", "custom-value")
	if got := GetHeader(req, "X-Custom"); got != "custom-value" {
		t.Fatalf("GetHeader = %q, want custom-value", got)
	}
	if got := GetHeader(req, "Missing"); got != "" {
		t.Fatalf("GetHeader(Missing) = %q, want empty", got)
	}
}

func TestGetClientIp(t *testing.T) {
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-Real-IP", "1.2.3.4")
	if got := GetClientIp(req); got != "1.2.3.4" {
		t.Fatalf("GetClientIp = %q, want 1.2.3.4", got)
	}
}
