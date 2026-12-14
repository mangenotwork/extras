package httpser

import (
	"io/ioutil"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mangenotwork/extras/common/conf"
)

func TestHelloHandler(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/hello", nil)
	Hello(rec, req)

	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Hello") {
		t.Fatalf("body = %q, want contains Hello", rec.Body.String())
	}
}

func TestHealthHandler(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/health", nil)
	Health(rec, req)

	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if strings.TrimSpace(rec.Body.String()) != "true" {
		t.Fatalf("body = %q, want true", rec.Body.String())
	}
}

func TestIndexFallbackToHello(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/", nil)
	Index(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Hello") {
		t.Fatalf("Index(/) status=%d body=%q", rec.Code, rec.Body.String())
	}
}

func TestIndexWithStaticPrefix(t *testing.T) {
	// /img /static /views 前缀走文件读取逻辑, 文件不存在时返回 404
	for _, p := range []string{"/img/nope.png", "/static/nope.css", "/views/nope.html"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", p, nil)
		Index(rec, req)
		if rec.Code != 404 {
			t.Fatalf("Index(%s) status = %d, want 404", p, rec.Code)
		}
	}
}

func TestNewEngineRoutes(t *testing.T) {
	engine := NewEngine()
	if engine.GetMux() == nil {
		t.Fatalf("GetMux() = nil")
	}

	ts := httptest.NewServer(engine.GetMux())
	defer ts.Close()

	cases := []struct {
		path      string
		wantCode  int
		wantBody  string
	}{
		{"/hello", 200, "Hello"},
		{"/health", 200, "true"},
		{"/", 200, "Hello"},
		{"/not-registered-path", 200, "Hello"}, // 兜底 / 路由
	}
	for _, c := range cases {
		resp, err := http.Get(ts.URL + c.path)
		if err != nil {
			t.Fatalf("GET %s err = %v", c.path, err)
		}
		body, _ := ioutil.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != c.wantCode {
			t.Fatalf("GET %s status = %d, want %d", c.path, resp.StatusCode, c.wantCode)
		}
		if !strings.Contains(string(body), c.wantBody) {
			t.Fatalf("GET %s body = %q, want contains %q", c.path, string(body), c.wantBody)
		}
	}
}

func TestEngineRouter(t *testing.T) {
	engine := NewEngine()
	engine.Router("/api/echo", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte("echo:" + r.URL.Query().Get("q")))
	})

	ts := httptest.NewServer(engine.GetMux())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/echo?q=hi")
	if err != nil {
		t.Fatalf("GET err = %v", err)
	}
	body, _ := ioutil.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if !strings.Contains(string(body), "echo:hi") {
		t.Fatalf("body = %q, want echo:hi", string(body))
	}
}

func TestEngineRouterFunc(t *testing.T) {
	engine := NewEngine()
	engine.RouterFunc("/raw", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(202)
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/raw", nil)
	engine.GetMux().ServeHTTP(rec, req)
	if rec.Code != 202 {
		t.Fatalf("status = %d, want 202", rec.Code)
	}
}

func TestSimpleEngine(t *testing.T) {
	engine := SimpleEngine()
	if engine.GetMux() == nil {
		t.Fatalf("SimpleEngine GetMux() = nil")
	}
	// SimpleEngine 不注册任何路由
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/", nil)
	engine.GetMux().ServeHTTP(rec, req)
	if rec.Code != 404 {
		t.Fatalf("SimpleEngine(/) status = %d, want 404", rec.Code)
	}

	// 注册路由后可用
	engine.Router("/ok", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	})
	rec = httptest.NewRecorder()
	req = httptest.NewRequest("GET", "/ok", nil)
	engine.GetMux().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("SimpleEngine(/ok) status = %d, want 200", rec.Code)
	}
}

func TestEngineOpenPprof(t *testing.T) {
	engine := NewEngine()
	engine.OpenPprof()

	ts := httptest.NewServer(engine.GetMux())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/debug/pprof/")
	if err != nil {
		t.Fatalf("GET pprof err = %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("pprof status = %d, want 200", resp.StatusCode)
	}
}

func TestNewResponseWriter(t *testing.T) {
	rec := httptest.NewRecorder()
	lrw := NewResponseWriter(rec)
	if lrw.StatusCode != http.StatusOK {
		t.Fatalf("StatusCode = %d, want 200", lrw.StatusCode)
	}
	lrw.WriteHeader(201)
	if lrw.StatusCode != 201 {
		t.Fatalf("StatusCode after WriteHeader = %d, want 201", lrw.StatusCode)
	}
	if rec.Code != 201 {
		t.Fatalf("underlying recorder code = %d, want 201", rec.Code)
	}
}

func TestBaseMiddleware(t *testing.T) {
	called := false
	h := Base(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(201)
		_, _ = w.Write([]byte("ok"))
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/x?a=1", nil)
	req.Header.Set("X-Real-IP", "1.1.1.1")
	h.ServeHTTP(rec, req)

	if !called {
		t.Fatalf("Base middleware did not call next handler")
	}
	if rec.Code != 201 {
		t.Fatalf("status = %d, want 201", rec.Code)
	}
	if rec.Body.String() != "ok" {
		t.Fatalf("body = %q, want ok", rec.Body.String())
	}
}

func TestBaseFunc(t *testing.T) {
	called := false
	h := BaseFunc(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/y", nil)
	req.RemoteAddr = "9.9.9.9:1234"
	h.ServeHTTP(rec, req)
	if !called {
		t.Fatalf("BaseFunc did not call next handler")
	}
}

// conf.Arg.HttpServer 未初始化时 Run/HttpServer 会 panic (nil 解引用)
func TestEngineRunNilConfPanics(t *testing.T) {
	old := conf.Arg.HttpServer
	conf.Arg.HttpServer = nil
	t.Cleanup(func() { conf.Arg.HttpServer = old })

	engine := NewEngine()
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("Engine.Run with nil HttpServer conf expected panic, got none")
		}
	}()
	engine.Run()
}

func TestHttpServerNilConfPanics(t *testing.T) {
	old := conf.Arg.HttpServer
	conf.Arg.HttpServer = nil
	t.Cleanup(func() { conf.Arg.HttpServer = old })

	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("HttpServer with nil HttpServer conf expected panic, got none")
		}
	}()
	HttpServer(http.NewServeMux())
}
