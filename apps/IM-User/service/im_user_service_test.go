package service

// Unit tests for the IM-User user service. The DB backed methods (Register
// happy path, Token with a valid password, AuthToken with a valid token) call
// dao.UserDao which needs gorm/MySQL; only the pure validation branches and the
// pre-DAO failure paths are covered here.

import (
	"testing"

	"github.com/mangenotwork/extras/common/conf"
	commonjwt "github.com/mangenotwork/extras/common/jwt"
)

func TestMain(m *testing.M) {
	conf.Arg.Jwt = &conf.Jwt{Secret: "im-user-service-secret", Expire: 3600}
	m.Run()
}

func TestVerifyName(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"empty", "", true},
		{"one char", "a", false},
		{"15 chars", "123456789012345", false},
		{"16 chars", "1234567890123456", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := (&UserParam{Name: tc.input}).verifyName()
			if (err != nil) != tc.wantErr {
				t.Fatalf("verifyName(%q): wantErr=%v got %v", tc.input, tc.wantErr, err)
			}
		})
	}
}

func TestVerifyAccount(t *testing.T) {
	cases := []struct {
		input   string
		wantErr bool
	}{
		{"", true},
		{"a", false},
		{"123456789012345", false},
		{"1234567890123456", true},
	}
	for _, tc := range cases {
		if err := (&UserParam{Account: tc.input}).verifyAccount(); (err != nil) != tc.wantErr {
			t.Fatalf("verifyAccount(%q): wantErr=%v got %v", tc.input, tc.wantErr, err)
		}
	}
}

func TestVerifyPassword(t *testing.T) {
	cases := []struct {
		input   string
		wantErr bool
	}{
		{"", true},
		{"12345", true},
		{"123456", false},
		{"a-long-password", false},
	}
	for _, tc := range cases {
		if err := (&UserParam{Password: tc.input}).verifyPassword(); (err != nil) != tc.wantErr {
			t.Fatalf("verifyPassword(%q): wantErr=%v got %v", tc.input, tc.wantErr, err)
		}
	}
}

func TestRegisterValidationFailures(t *testing.T) {
	cases := []struct {
		name string
		param UserParam
	}{
		{"bad name", UserParam{Name: "", Account: "acct", Password: "123456"}},
		{"long name", UserParam{Name: "1234567890123456", Account: "acct", Password: "123456"}},
		{"bad account", UserParam{Name: "nick", Account: "", Password: "123456"}},
		{"long account", UserParam{Name: "nick", Account: "1234567890123456", Password: "123456"}},
		{"short password", UserParam{Name: "nick", Account: "acct", Password: "123"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// All these return before the DAO is touched.
			if got := tc.param.Register(); got == "" {
				t.Fatal("expected a validation message")
			}
		})
	}
}

func TestTokenShortPassword(t *testing.T) {
	// verifyPassword fails before the DAO lookup.
	token, uid, err := (&UserParam{Account: "acct", Password: "123"}).Token()
	if err == nil {
		t.Fatalf("expected error, got token=%q uid=%q", token, uid)
	}
	if token != "" || uid != "" {
		t.Fatalf("token/uid must be empty on error: %q/%q", token, uid)
	}
}

func TestAuthTokenInvalidToken(t *testing.T) {
	cases := []string{"", "not-a-token", "a.b.c"}
	for _, token := range cases {
		state, uid, err := (&UserParam{TokenStr: token}).AuthToken()
		if err == nil {
			t.Fatalf("token %q: expected error", token)
		}
		if state != 2 {
			t.Fatalf("token %q: state: want 2 got %d", token, state)
		}
		if uid != "" {
			t.Fatalf("token %q: uid must be empty, got %q", token, uid)
		}
	}
}

func TestAuthTokenExpiredToken(t *testing.T) {
	// common/jwt.Token() always writes Expire = now + conf.Arg.Jwt.Expire, so an
	// already expired token is produced by temporarily setting Expire to 0.
	orig := conf.Arg.Jwt.Expire
	conf.Arg.Jwt.Expire = 0
	t.Cleanup(func() { conf.Arg.Jwt.Expire = orig })

	j := commonjwt.NewJWT()
	j.AddClaims("uid", "00010001")
	token, err := j.Token()
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	// IsExpire only works on a parsed token (json numbers decode as float64):
	// see the report's suspicious-logic list.
	parsed := commonjwt.NewJWT()
	if err := parsed.ParseToken(token); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !parsed.IsExpire() {
		t.Fatal("token generated with Expire=0 should already be expired")
	}

	// AuthToken must report state 2 with an error before reaching the DAO.
	state, uid, err := (&UserParam{TokenStr: token}).AuthToken()
	if err == nil {
		t.Fatalf("expected expired token error, got uid=%q", uid)
	}
	if state != 2 || uid != "" {
		t.Fatalf("expired token: want state 2 and empty uid, got %d/%q", state, uid)
	}
}

func TestAuthTokenFreshTokenIsNotExpired(t *testing.T) {
	j := commonjwt.NewJWT()
	j.AddClaims("uid", "00010001")
	token, err := j.Token()
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	parsed := commonjwt.NewJWT()
	if err := parsed.ParseToken(token); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if parsed.IsExpire() {
		t.Fatal("freshly generated token must not be expired")
	}
}
