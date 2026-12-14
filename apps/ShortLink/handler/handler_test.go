package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestErrorHandlers(t *testing.T) {
	cases := []struct {
		name       string
		fn         func(http.ResponseWriter, *http.Request)
		wantCode   int
		wantSubstr string
	}{
		{"Error", Error, http.StatusNotFound, "Error"},
		{"NotPrivacy", NotPrivacy, http.StatusUnauthorized, "Error"},
		{"WhiteNote", WhiteNote, http.StatusUnauthorized, "白名单"},
		{"BlockNote", BlockNote, http.StatusUnauthorized, "黑名单"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c.fn(rec, httptest.NewRequest(http.MethodGet, "/", nil))
			if rec.Code != c.wantCode {
				t.Fatalf("status = %d, want %d", rec.Code, c.wantCode)
			}
			if !strings.Contains(rec.Body.String(), c.wantSubstr) {
				t.Fatalf("body = %q, 应包含 %q", rec.Body.String(), c.wantSubstr)
			}
		})
	}
}

// Hello/Add/Get/Modify/Del 内部会访问 redis（model.ShortLink.Get/Save/Del），
// 本环境 redis 不可达，调用时会 panic，显式 skip。
func TestRedisBackedHandlersSkip(t *testing.T) {
	t.Skip("redis 不可达：Hello/Add/Get/Modify/Del 均调用 ShortLink 的 redis 存取；另外 Add 在 privacy 缺 password 分支后缺少 return，即使返回错误也会继续走到 redis 存取，跳过")
}
