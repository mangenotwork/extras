package httpser

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

type ipCase struct {
	name       string
	headers    map[string]string
	remoteAddr string
	want       string
}

func ipCases() []ipCase {
	return []ipCase{
		{name: "X-Forward-For 单个", headers: map[string]string{"X-Forward-For": "1.1.1.1"}, want: "1.1.1.1"},
		{name: "X-Forward-For 列表取第一个合法", headers: map[string]string{"X-Forward-For": "bad,2.2.2.2"}, want: "2.2.2.2"},
		{name: "X-Forward-For 全部非法则看 RemoteAddr", headers: map[string]string{"X-Forward-For": "bad,also-bad"}, remoteAddr: "9.9.9.9:1234", want: "9.9.9.9"},
		{name: "X-Real-IP", headers: map[string]string{"X-Real-IP": "3.3.3.3"}, want: "3.3.3.3"},
		{name: "X-Real-IP 非法则看 RemoteAddr", headers: map[string]string{"X-Real-IP": "nope"}, remoteAddr: "4.4.4.4:80", want: "4.4.4.4"},
		{name: "RemoteAddr", remoteAddr: "5.5.5.5:8080", want: "5.5.5.5"},
		{name: "RemoteAddr 非法", remoteAddr: "no-port", want: "0.0.0.0"},
		{name: "RemoteAddr 为空", remoteAddr: "", want: "0.0.0.0"},
		{name: "规范头 X-Forwarded-For 不生效", headers: map[string]string{"X-Forwarded-For": "6.6.6.6"}, remoteAddr: "7.7.7.7:1", want: "7.7.7.7"},
		{name: "X-Forward-For 优先于 X-Real-IP", headers: map[string]string{"X-Forward-For": "8.8.8.8", "X-Real-IP": "3.3.3.3"}, want: "8.8.8.8"},
	}
}

func buildIPRequest(c ipCase) *http.Request {
	req := httptest.NewRequest("GET", "/", nil)
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}
	req.RemoteAddr = c.remoteAddr
	return req
}

// TestGetIP 覆盖 middleware.go 中的 GetIP
func TestGetIP(t *testing.T) {
	for _, c := range ipCases() {
		got := GetIP(buildIPRequest(c))
		if got != c.want {
			t.Errorf("%s: GetIP = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestGetIp 覆盖 http_out.go 中的 GetIp
func TestGetIp(t *testing.T) {
	for _, c := range ipCases() {
		got := GetIp(buildIPRequest(c))
		if got != c.want {
			t.Errorf("%s: GetIp = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestIpVisitorGetVisitorAndLimit(t *testing.T) {
	ipv := NewIpVisitor()
	limiter := ipv.GetVisitor("1.1.1.1")
	if limiter == nil {
		t.Fatalf("GetVisitor returned nil limiter")
	}

	allowed := 0
	for i := 0; i < 11; i++ {
		if limiter.AllowN(time.Now(), 1) {
			allowed++
		}
	}
	if allowed != 10 {
		t.Fatalf("allowed = %d, want 10 (burst=10)", allowed)
	}

	// 同一个 ip 返回同一个 limiter, 且此时已耗尽
	same := ipv.GetVisitor("1.1.1.1")
	if same != limiter {
		t.Fatalf("GetVisitor should return the same limiter for same ip")
	}
	if same.AllowN(time.Now(), 1) {
		t.Fatalf("limiter should be exhausted after 10 tokens")
	}

	// 不同 ip 有独立限额
	other := ipv.GetVisitor("2.2.2.2")
	if other == limiter {
		t.Fatalf("different ip should have different limiter")
	}
	if !other.AllowN(time.Now(), 1) {
		t.Fatalf("new ip limiter should allow first request")
	}
}

func TestIpVisitorWhiteBlackList(t *testing.T) {
	ipv := NewIpVisitor()
	// NewIpVisitor 未初始化这两个 map, 这里按使用方约定手工初始化
	ipv.WhiteList = make(map[string]struct{})
	ipv.BlackList = make(map[string]struct{})

	if ipv.IsWhiteList("1.1.1.1") {
		t.Fatalf("IsWhiteList on empty whitelist = true")
	}
	ipv.AddWhiteList("1.1.1.1")
	if !ipv.IsWhiteList("1.1.1.1") {
		t.Fatalf("IsWhiteList after AddWhiteList = false")
	}
	ipv.DelWhiteList("1.1.1.1")
	if ipv.IsWhiteList("1.1.1.1") {
		t.Fatalf("IsWhiteList after DelWhiteList = true")
	}

	if ipv.IsBlackList("2.2.2.2") {
		t.Fatalf("IsBlackList on empty blacklist = true")
	}
	ipv.AddBlackList("2.2.2.2")
	if !ipv.IsBlackList("2.2.2.2") {
		t.Fatalf("IsBlackList after AddBlackList = false")
	}
	ipv.DelBlackList("2.2.2.2")
	if ipv.IsBlackList("2.2.2.2") {
		t.Fatalf("IsBlackList after DelBlackList = true")
	}

	// 未初始化的 map 读操作安全(返回 false)
	fresh := NewIpVisitor()
	if fresh.IsWhiteList("x") || fresh.IsBlackList("x") {
		t.Fatalf("nil map read should be false")
	}
}

// AddWhiteList/AddBlackList 在 map 未初始化时会 panic (真实行为)
func TestIpVisitorAddListOnNilMapPanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("AddWhiteList on nil WhiteList map expected panic, got none")
		}
	}()
	ipv := NewIpVisitor()
	ipv.AddWhiteList("1.1.1.1")
}

func TestIpVisitorCleanupVisitors(t *testing.T) {
	ipv := NewIpVisitor()
	ipv.ips["old-ip"] = &visitor{
		limiter:  rate.NewLimiter(rate.Every(time.Second), 1),
		lastSeen: time.Now().Add(-2 * time.Hour),
	}
	ipv.ips["new-ip"] = &visitor{
		limiter:  rate.NewLimiter(rate.Every(time.Second), 1),
		lastSeen: time.Now(),
	}

	ipv.CleanupVisitors()

	deadline := time.Now().Add(time.Second)
	for {
		ipv.mtx.Lock()
		_, oldExists := ipv.ips["old-ip"]
		_, newExists := ipv.ips["new-ip"]
		ipv.mtx.Unlock()
		if !oldExists && newExists {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("CleanupVisitors did not remove stale ip: oldExists=%v newExists=%v", oldExists, newExists)
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestReqLimitBlackList(t *testing.T) {
	ipv := NewIpVisitor()
	ipv.WhiteList = make(map[string]struct{})
	ipv.BlackList = map[string]struct{}{"1.2.3.4": {}}

	called := false
	h := ReqLimit(ipv, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-Real-IP", "1.2.3.4")
	h.ServeHTTP(rec, req)

	if called {
		t.Fatalf("blacklisted ip should not reach next handler")
	}
	if !strings.Contains(rec.Body.String(), "黑名单") {
		t.Fatalf("body = %q, want 黑名单 hint", rec.Body.String())
	}
}

func TestReqLimitWhiteListBypassesLimiter(t *testing.T) {
	ipv := NewIpVisitor()
	ipv.WhiteList = map[string]struct{}{"1.2.3.4": {}}
	ipv.BlackList = make(map[string]struct{})

	calls := 0
	h := ReqLimit(ipv, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
	}))

	for i := 0; i < 15; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set("X-Real-IP", "1.2.3.4")
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
		t.Fatalf("whitelisted request #%d status = %d, want 200", i, rec.Code)
		}
	}
	if calls != 15 {
		t.Fatalf("whitelisted calls = %d, want 15 (不受限流影响)", calls)
	}
}

func TestReqLimitRateLimited(t *testing.T) {
	ipv := NewIpVisitor()
	ipv.WhiteList = make(map[string]struct{})
	ipv.BlackList = make(map[string]struct{})

	calls := 0
	h := ReqLimit(ipv, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
	}))

	for i := 0; i < 11; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set("X-Real-IP", "3.3.3.3")
		h.ServeHTTP(rec, req)

		if i < 10 {
			if rec.Code != 200 {
				t.Fatalf("request #%d status = %d, want 200", i, rec.Code)
			}
			continue
		}
		// 第 11 个请求超出 burst=10 限额
		if rec.Code != http.StatusTooManyRequests {
			t.Fatalf("request #%d status = %d, want 429", i, rec.Code)
		}
	}
	if calls != 10 {
		t.Fatalf("handler calls = %d, want 10 (第 11 个被限流)", calls)
	}
}
