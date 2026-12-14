package handler

// Handler tests for IM-User. Register/Login happy paths and JwtGet with a token
// for an existing user need MySQL (dao.UserDao), which is unavailable here, so
// only the validation failure paths, the pure JWT endpoints and the gRPC
// wrappers' failure branches are covered.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mangenotwork/extras/apps/IM-User/proto"
	"github.com/mangenotwork/extras/common/conf"
	"github.com/mangenotwork/extras/common/httpser"
	commonjwt "github.com/mangenotwork/extras/common/jwt"
)

func TestMain(m *testing.M) {
	conf.Arg.Jwt = &conf.Jwt{Secret: "im-user-handler-secret", Expire: 3600}
	m.Run()
}

func decodeBody(t *testing.T, b []byte) httpser.HttpOutBody {
	t.Helper()
	var out httpser.HttpOutBody
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("invalid json body: %v (%s)", err, string(b))
	}
	return out
}

func jsonRequest(method, target, body string) *http.Request {
	return httptest.NewRequest(method, target, strings.NewReader(body))
}

func TestRegisterValidationFailure(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"empty name", `{"name":"","account":"acct","password":"123456"}`},
		{"name too long", `{"name":"1234567890123456","account":"acct","password":"123456"}`},
		{"empty account", `{"name":"nick","account":"","password":"123456"}`},
		{"short password", `{"name":"nick","account":"acct","password":"123"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			Register(w, jsonRequest(http.MethodPost, "/register", tc.body))
			out := decodeBody(t, w.Body.Bytes())
			if out.Code != 0 {
				t.Fatalf("code: want 0 got %d (%+v)", out.Code, out)
			}
			msg, ok := out.Data.(string)
			if !ok || msg == "" {
				t.Fatalf("expected a validation message, got %v", out.Data)
			}
		})
	}
}

func TestLoginShortPassword(t *testing.T) {
	w := httptest.NewRecorder()
	Login(w, jsonRequest(http.MethodPost, "/login", `{"account":"acct","password":"123"}`))
	out := decodeBody(t, w.Body.Bytes())
	if out.Code != 2000 {
		t.Fatalf("code: want 2000 got %d (%+v)", out.Code, out)
	}
	if out.Msg == "" {
		t.Fatal("expected an error message")
	}
}

func TestJwtHandler(t *testing.T) {
	w := httptest.NewRecorder()
	Jwt(w, httptest.NewRequest(http.MethodGet, "/test", nil))
	out := decodeBody(t, w.Body.Bytes())
	if out.Code != 0 {
		t.Fatalf("code: want 0 got %d (%+v)", out.Code, out)
	}
	token, ok := out.Data.(string)
	if !ok || token == "" {
		t.Fatalf("expected token string, got %v", out.Data)
	}

	j := commonjwt.NewJWT()
	if err := j.ParseToken(token); err != nil {
		t.Fatalf("generated token does not parse: %v", err)
	}
	if j.GetInt("uid") != 100 {
		t.Fatalf("uid claim: want 100 got %v", j.Get("uid"))
	}
	if j.GetString("name") != "aaaa" {
		t.Fatalf("name claim: want aaaa got %q", j.GetString("name"))
	}
	if !j.GetBool("isok") {
		t.Fatal("isok claim: want true")
	}
	if j.IsExpire() {
		t.Fatal("token must not be expired")
	}
}

func TestJwtGetWithValidToken(t *testing.T) {
	j := commonjwt.NewJWT()
	j.AddClaims("uid", 100)
	token, err := j.Token()
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	w := httptest.NewRecorder()
	JwtGet(w, httptest.NewRequest(http.MethodGet, "/t?token="+token, nil))
	out := decodeBody(t, w.Body.Bytes())
	if out.Code != 0 {
		t.Fatalf("code: want 0 got %d (%+v)", out.Code, out)
	}
	if out.Data != token {
		t.Fatalf("handler should echo the token, got %v", out.Data)
	}
}

func TestJwtGetWithInvalidToken(t *testing.T) {
	w := httptest.NewRecorder()
	JwtGet(w, httptest.NewRequest(http.MethodGet, "/t?token=bad.token", nil))
	out := decodeBody(t, w.Body.Bytes())
	if out.Code != 404 {
		t.Fatalf("code: want 404 got %d (%+v)", out.Code, out)
	}
	if out.Msg == "" {
		t.Fatal("expected an error message")
	}
}

// ---------------------------------------------------------------------------
// gRPC service wrappers (failure branches only: success needs MySQL)
// ---------------------------------------------------------------------------

func TestGRPCAuthenticationInvalidToken(t *testing.T) {
	s := &GRPCService{}
	for _, token := range []string{"", "bad-token"} {
		resp, err := s.Authentication(context.Background(), &proto.AuthReq{Token: token})
		if err == nil {
			t.Fatalf("token %q: expected error", token)
		}
		if resp == nil {
			t.Fatalf("token %q: response must not be nil", token)
		}
		if resp.State != 2 {
			t.Fatalf("token %q: state: want 2 got %d", token, resp.State)
		}
		if resp.Uid != "" {
			t.Fatalf("token %q: uid must be empty, got %q", token, resp.Uid)
		}
	}
}

func TestGRPCLoginShortPassword(t *testing.T) {
	s := &GRPCService{}
	resp, err := s.Login(context.Background(), &proto.LoginReq{Account: "acct", Password: "123"})
	if err == nil {
		t.Fatal("expected error for short password")
	}
	if resp == nil {
		t.Fatal("response must not be nil")
	}
	if resp.State != 2 {
		t.Fatalf("state: want 2 got %d", resp.State)
	}
	if resp.Token != "" || resp.Uid != "" {
		t.Fatalf("token/uid must be empty, got %q/%q", resp.Token, resp.Uid)
	}
}
