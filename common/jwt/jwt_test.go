package jwt

import (
	"testing"

	gjwt "github.com/dgrijalva/jwt-go"
	"github.com/mangenotwork/extras/common/conf"
)

func setJwtConf(t *testing.T, secret string, expire int) {
	t.Helper()
	old := conf.Arg.Jwt
	conf.Arg.Jwt = &conf.Jwt{Secret: secret, Expire: expire}
	t.Cleanup(func() { conf.Arg.Jwt = old })
}

func TestNewJWT(t *testing.T) {
	setJwtConf(t, "unit-secret", 3600)
	j := NewJWT()
	if j == nil {
		t.Fatalf("NewJWT = nil")
	}
	if j.Secret != "unit-secret" {
		t.Fatalf("j.Secret = %q, want unit-secret", j.Secret)
	}
	if j.Expire != 3600 {
		t.Fatalf("j.Expire = %d, want 3600", j.Expire)
	}
	if j.Claims == nil {
		t.Fatalf("j.Claims should be initialized")
	}
}

// conf.Arg.Jwt 未初始化时 NewJWT 会 panic
func TestNewJWTNilConfPanics(t *testing.T) {
	old := conf.Arg.Jwt
	conf.Arg.Jwt = nil
	t.Cleanup(func() { conf.Arg.Jwt = old })

	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("NewJWT with nil conf.Arg.Jwt expected panic, got none")
		}
	}()
	NewJWT()
}

func TestTokenAndParseToken(t *testing.T) {
	setJwtConf(t, "unit-secret", 3600)
	j := NewJWT()
	j.AddClaims("user", "u-1")

	token, err := j.Token()
	if err != nil {
		t.Fatalf("Token() err = %v", err)
	}
	if token == "" {
		t.Fatalf("Token() returned empty token")
	}
	// Token() 直接写入 int64 类型的 Expire
	if _, ok := j.Claims["Expire"].(int64); !ok {
		t.Fatalf("Claims[Expire] type = %T, want int64", j.Claims["Expire"])
	}

	parsed := NewJWT()
	if err := parsed.ParseToken(token); err != nil {
		t.Fatalf("ParseToken err = %v", err)
	}
	if got := parsed.GetString("user"); got != "u-1" {
		t.Fatalf("GetString(user) = %q, want u-1", got)
	}
	// 解析后 JSON 数字为 float64
	if _, ok := parsed.Claims["Expire"].(float64); !ok {
		t.Fatalf("parsed Claims[Expire] type = %T, want float64", parsed.Claims["Expire"])
	}
	if got := parsed.GetFloat64("Expire"); got <= 0 {
		t.Fatalf("GetFloat64(Expire) = %v, want > 0", got)
	}
	if parsed.IsExpire() {
		t.Fatalf("IsExpire() = true for a 1 hour token")
	}
}

func TestAddClaimsChaining(t *testing.T) {
	setJwtConf(t, "unit-secret", 3600)
	j := NewJWT()
	got := j.AddClaims("k1", "v1").AddClaims("k2", 42)
	if got != j {
		t.Fatalf("AddClaims should return receiver for chaining")
	}
	if v, _ := j.Claims["k1"].(string); v != "v1" {
		t.Fatalf("Claims[k1] = %v, want v1", j.Claims["k1"])
	}

	token, err := j.Token()
	if err != nil {
		t.Fatalf("Token() err = %v", err)
	}
	parsed := NewJWT()
	if err := parsed.ParseToken(token); err != nil {
		t.Fatalf("ParseToken err = %v", err)
	}
	if got := parsed.GetFloat64("k2"); got != 42 {
		t.Fatalf("GetFloat64(k2) = %v, want 42", got)
	}
	if got := parsed.GetInt("k2"); got != 42 {
		t.Fatalf("GetInt(k2) = %d, want 42", got)
	}
	if got := parsed.GetInt64("k2"); got != 42 {
		t.Fatalf("GetInt64(k2) = %d, want 42", got)
	}
	// 数字 claim 转 string 应返回零值
	if got := parsed.GetString("k2"); got != "" {
		t.Fatalf("GetString(number) = %q, want empty", got)
	}
	if got := parsed.GetBool("k2"); got != false {
		t.Fatalf("GetBool(number) = %v, want false", got)
	}
}

func TestExpiredToken(t *testing.T) {
	old := conf.Arg.Jwt
	conf.Arg.Jwt = &conf.Jwt{Secret: "unit-secret", Expire: -60}
	t.Cleanup(func() { conf.Arg.Jwt = old })

	j := NewJWT()
	token, err := j.Token()
	if err != nil {
		t.Fatalf("Token() err = %v", err)
	}
	parsed := NewJWT()
	if err := parsed.ParseToken(token); err != nil {
		t.Fatalf("ParseToken err = %v", err)
	}
	if !parsed.IsExpire() {
		t.Fatalf("IsExpire() = false for an expired token")
	}
}

// IsExpire 依赖 Claims[Expire] 为 float64; Token() 之后未 Parse 直接调用会 panic
func TestIsExpireBeforeParsePanics(t *testing.T) {
	setJwtConf(t, "unit-secret", 3600)
	j := NewJWT()
	if _, err := j.Token(); err != nil {
		t.Fatalf("Token() err = %v", err)
	}
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("IsExpire with int64 claim expected panic, got none")
		}
	}()
	j.IsExpire()
}

func TestParseTokenWrongSecret(t *testing.T) {
	setJwtConf(t, "secret-a", 3600)
	signer := NewJWT()
	token, err := signer.Token()
	if err != nil {
		t.Fatalf("Token() err = %v", err)
	}

	other := NewJWT()
	other.Secret = "secret-b"
	if err := other.ParseToken(token); err == nil {
		t.Fatalf("ParseToken with wrong secret expected error, got nil")
	}
}

func TestParseTokenInvalid(t *testing.T) {
	setJwtConf(t, "unit-secret", 3600)
	j := NewJWT()
	for _, bad := range []string{"", "not-a-jwt", "a.b.c"} {
		if err := j.ParseToken(bad); err == nil {
			t.Fatalf("ParseToken(%q) expected error, got nil", bad)
		}
	}
}

func TestParseTokenOtherAlgorithm(t *testing.T) {
	setJwtConf(t, "unit-secret", 3600)
	// none 算法签名应被 jwt-go 拒绝
	noneToken, err := gjwt.New(gjwt.SigningMethodNone).SignedString(gjwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("sign none token err = %v", err)
	}
	j := NewJWT()
	if err := j.ParseToken(noneToken); err == nil {
		t.Fatalf("ParseToken(none alg) expected error, got nil")
	}
}

func TestGettersZeroValues(t *testing.T) {
	j := &JWT{Claims: gjwt.MapClaims{}}
	if j.Get("missing") != nil {
		t.Fatalf("Get(missing) = %v, want nil", j.Get("missing"))
	}
	if got := j.GetFloat64("missing"); got != 0 {
		t.Fatalf("GetFloat64(missing) = %v, want 0", got)
	}
	if got := j.GetInt("missing"); got != 0 {
		t.Fatalf("GetInt(missing) = %d, want 0", got)
	}
	if got := j.GetInt64("missing"); got != 0 {
		t.Fatalf("GetInt64(missing) = %d, want 0", got)
	}
	if got := j.GetString("missing"); got != "" {
		t.Fatalf("GetString(missing) = %q, want empty", got)
	}
	if got := j.GetBool("missing"); got != false {
		t.Fatalf("GetBool(missing) = %v, want false", got)
	}

	// 类型不符返回零值
	j.Claims["s"] = 1
	j.Claims["b"] = "true"
	j.Claims["f"] = "x"
	if got := j.GetString("s"); got != "" {
		t.Fatalf("GetString(int) = %q, want empty", got)
	}
	if got := j.GetBool("b"); got != false {
		t.Fatalf("GetBool(string) = %v, want false", got)
	}
	if got := j.GetFloat64("f"); got != 0 {
		t.Fatalf("GetFloat64(string) = %v, want 0", got)
	}

	// 类型正确时返回真实值
	j.Claims["str"] = "value"
	j.Claims["bl"] = true
	j.Claims["num"] = float64(7)
	j.Claims["intv"] = 5
	if got := j.GetString("str"); got != "value" {
		t.Fatalf("GetString(str) = %q, want value", got)
	}
	if got := j.GetBool("bl"); got != true {
		t.Fatalf("GetBool(bl) = %v, want true", got)
	}
	if got := j.GetFloat64("num"); got != 7 {
		t.Fatalf("GetFloat64(num) = %v, want 7", got)
	}
	// int 不是 float64, 返回 0 (真实行为)
	if got := j.GetFloat64("intv"); got != 0 {
		t.Fatalf("GetFloat64(int) = %v, want 0", got)
	}
	if got := j.Get("num"); got == nil {
		t.Fatalf("Get(num) = nil")
	}
}

func TestPrintNoPanic(t *testing.T) {
	j := &JWT{Claims: gjwt.MapClaims{"a": 1, "b": "x"}}
	j.Print()
}

func TestSecretKeyfunc(t *testing.T) {
	j := &JWT{Secret: "k"}
	keyFunc := j.secret()
	if keyFunc == nil {
		t.Fatalf("secret() returned nil Keyfunc")
	}
	key, err := keyFunc(&gjwt.Token{})
	if err != nil {
		t.Fatalf("Keyfunc err = %v", err)
	}
	if string(key.([]byte)) != "k" {
		t.Fatalf("Keyfunc key = %v, want k", key)
	}
}