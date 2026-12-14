package service

import (
	"bytes"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"hash"
	"testing"

	"golang.org/x/crypto/pbkdf2"
)

var (
	aesKey16 = []byte("1234567890123456")
	aesKey24 = []byte("123456789012345678901234")
	aesKey32 = []byte("12345678901234567890123456789012")
	aesIV16  = []byte("abcdefghijklmnop")
	desKey8  = []byte("12345678")
	desIV8   = []byte("abcdefgh")
)

func assertRoundTrip(t *testing.T, enc func([]byte, []byte) ([]byte, error), dec func([]byte, []byte) ([]byte, error), plain, key []byte) []byte {
	t.Helper()
	cipherText, err := enc(plain, key)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if len(cipherText) == 0 && len(plain) > 0 {
		t.Fatal("密文为空")
	}
	got, err := dec(cipherText, key)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("往返失败:\n plain = %q\n got   = %q\n cipher= %q", plain, got, hex.EncodeToString(cipherText))
	}
	return cipherText
}

func recoverBool(f func()) (panicked bool) {
	defer func() {
		if r := recover(); r != nil {
			panicked = true
		}
	}()
	f()
	return false
}

// ------------------------- AES CBC -------------------------

func TestAESCBCRoundTrip(t *testing.T) {
	plaintexts := [][]byte{
		[]byte("hello world"),
		[]byte("1234567890123456"),         // 正好一个块
		[]byte("0123456789abcdef01234567"), // 25 字节会填充
		[]byte("中文内容中文内容中文内容"),
		bytes.Repeat([]byte("A"), 100),
	}
	for _, typeName := range []string{"cbc", "Cbc", CBC} {
		enc := NewAES(typeName, aesIV16)
		for _, p := range plaintexts {
			assertRoundTrip(t, enc.Encrypt, enc.Decrypt, p, aesKey16)
		}
	}
}

func TestAESCBCDefaultIV(t *testing.T) {
	plain := []byte("default iv test")
	enc := NewAES("cbc")
	cipherText, err := enc.Encrypt(plain, aesKey16)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	dec := NewAES("cbc")
	got, err := dec.Decrypt(cipherText, aesKey16)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("默认 iv 往返失败: %q", got)
	}
}

func TestAESCBCKeySizes(t *testing.T) {
	plain := []byte("key size test")
	for _, key := range [][]byte{aesKey16, aesKey24, aesKey32} {
		assertRoundTrip(t, NewAES("cbc", aesIV16).Encrypt, NewAES("cbc", aesIV16).Decrypt, plain, key)
	}
}

func TestAESCBCInvalidKey(t *testing.T) {
	for _, key := range [][]byte{{}, []byte("12345"), bytes.Repeat([]byte("k"), 17)} {
		_, err := NewAES("cbc", aesIV16).Encrypt([]byte("x"), key)
		if err == nil {
			t.Fatalf("非法 key 长度 %d 应返回 error", len(key))
		}
	}
}

func TestAESCBCDecryptBadCiphertextPanics(t *testing.T) {
	enc := NewAES("cbc", aesIV16)
	cases := [][]byte{
		{},
		{1, 2, 3}, // 不是块大小的整数倍
	}
	for _, ct := range cases {
		if !recoverBool(func() { _, _ = enc.Decrypt(ct, aesKey16) }) {
			t.Fatalf("密文长度 %d 时 Decrypt 预期 panic", len(ct))
		}
	}
	t.Log("注意: AES-CBC Decrypt 对非法密文长度不返回 error, 而是 panic (cipher.CryptBlocks / padding)")
}

func TestAESCBCDecryptTamperedPanics(t *testing.T) {
	enc := NewAES("cbc", aesIV16)
	cipherText, err := enc.Encrypt([]byte("hello world"), aesKey16)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	cipherText[len(cipherText)-1] ^= 0xFF
	if !recoverBool(func() { _, _ = enc.Decrypt(cipherText, aesKey16) }) {
		t.Fatal("预期篡改密文后 CBC Decrypt panic (padding 越界)")
	}
	t.Log("注意: CBC 解密对篡改密文没有校验, 直接 panic (padding 越界)")
}

func TestNewAESUnknownTypeDefaultsToCBC(t *testing.T) {
	enc := NewAES("unknown-type")
	if _, ok := enc.(AES); !ok {
		t.Fatal("NewAES 应返回 AES 接口")
	}
	plain := []byte("fallback")
	ct, err := enc.Encrypt(plain, aesKey16)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	got, err := NewAES("unknown-type").Decrypt(ct, aesKey16)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("fallback CBC 往返失败: %q", got)
	}
}

// ------------------------- AES ECB -------------------------

func TestAESECBShortRoundTrip(t *testing.T) {
	// ≤15 字节明文(单块)时 ECB 往返正常
	plaintexts := [][]byte{[]byte("hello"), []byte("123456789012345"), []byte("中文")}
	for _, p := range plaintexts {
		assertRoundTrip(t, NewAES("ecb").Encrypt, NewAES("ecb").Decrypt, p, aesKey16)
	}
}

func TestAESECBLongTextIsBroken(t *testing.T) {
	// BUG: ecbObj.Encrypt/Decrypt 里 copy(encryptData, tmpData) 每次都从下标 0 覆盖,
	// 多块数据时只有最后一块被写入, 其余为 0, 往返失败。
	plain := []byte("1234567890123456") // 16 字节 -> 填充成 32 字节(2 块)
	enc := NewAES("ecb")
	cipherText, err := enc.Encrypt(plain, aesKey16)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if len(cipherText) != 32 {
		t.Fatalf("密文长度 = %d, want 32", len(cipherText))
	}
	got, err := enc.Decrypt(cipherText, aesKey16)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if bytes.Equal(got, plain) {
		t.Fatalf("预期多块 ECB 往返失败(已知 bug), 但结果正确: %q", got)
	}
	t.Logf("BUG 复现: AES-ECB 多块往返失败, 明文=%q 解密结果=%q", plain, got)
}

func TestAESECBWrongKey(t *testing.T) {
	enc := NewAES("ecb")
	ct, err := enc.Encrypt([]byte("hello"), aesKey16)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	var got []byte
	var decErr error
	if recoverBool(func() { got, decErr = enc.Decrypt(ct, []byte("abcdefghijklmnop")) }) {
		t.Log("错误 key 解密 panic (padding 越界), 说明 ECB 解密对错误 key 无健壮性")
		return
	}
	if decErr != nil {
		t.Fatalf("Decrypt 返回 error: %v", decErr)
	}
	if bytes.Equal(got, []byte("hello")) {
		t.Fatal("错误 key 不应解出明文")
	}
	t.Logf("错误 key 解密结果 = %q (ECB 无校验, 得到垃圾数据)", got)
}

func TestAESECBKeyPadding(t *testing.T) {
	// generateKey 会把任意长度 key 填充/折叠成 16 字节, 所以 3 字节 key 也能用
	plain := []byte("hello")
	key3 := []byte("123")
	ct, err := NewAES("ecb").Encrypt(plain, key3)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	got, err := NewAES("ecb").Decrypt(ct, key3)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("3 字节 key 往返失败: %q", got)
	}
	// 空 key 会被填充成 16 个 0, aes.NewCipher 依然接受
	if _, err := NewAES("ecb").Encrypt(plain, nil); err != nil {
		t.Logf("空 key 返回 error: %v", err)
	}
	// 32 字节 key 会被 XOR 折叠成 16 字节
	ct32, err := NewAES("ecb").Encrypt(plain, aesKey32)
	if err != nil {
		t.Fatalf("Encrypt(32 byte key): %v", err)
	}
	got32, err := NewAES("ecb").Decrypt(ct32, aesKey32)
	if err != nil {
		t.Fatalf("Decrypt(32 byte key): %v", err)
	}
	if !bytes.Equal(got32, plain) {
		t.Fatalf("32 字节 key 往返失败: %q", got32)
	}
}

func TestAESECBEmptyPlaintextPanics(t *testing.T) {
	// BUG: unPadding 从尾部找非 0 字节, 全 0 时下标越界 panic
	if !recoverBool(func() {
		ct, _ := NewAES("ecb").Encrypt(nil, aesKey16)
		_, _ = NewAES("ecb").Decrypt(ct, aesKey16)
	}) {
		t.Fatal("预期 ECB 空串加解密 panic (unPadding 越界)")
	}
	t.Log("BUG 复现: AES-ECB 加密空串后解密 panic (unPadding 全 0 时越界)")
}

// ------------------------- AES CFB -------------------------

func TestAESCFBRoundTrip(t *testing.T) {
	plaintexts := [][]byte{
		[]byte("hello cfb"),
		bytes.Repeat([]byte("x"), 100),
		[]byte("中文内容"),
	}
	for _, typeName := range []string{"cfb", "Cfb", CFB} {
		enc := NewAES(typeName)
		for _, p := range plaintexts {
			assertRoundTrip(t, enc.Encrypt, enc.Decrypt, p, aesKey16)
		}
	}
}

func TestAESCFBShortCiphertext(t *testing.T) {
	enc := NewAES("cfb")
	if _, err := enc.Decrypt([]byte{}, aesKey16); err == nil {
		t.Fatal("空密文应返回 error")
	}
	if _, err := enc.Decrypt([]byte("12345"), aesKey16); err == nil {
		t.Fatal("短密文应返回 error")
	}
	if _, err := enc.Decrypt(bytes.Repeat([]byte("a"), 16), aesKey16); err != nil {
		t.Fatalf("恰好 16 字节(只有 IV)密文不应报错: %v", err)
	}
}

func TestAESCFBWrongKeyNoAuth(t *testing.T) {
	enc := NewAES("cfb")
	ct, err := enc.Encrypt([]byte("secret data"), aesKey16)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	got, err := enc.Decrypt(ct, []byte("abcdefghijklmnop"))
	if err != nil {
		t.Fatalf("错误 key 不应返回 error (CFB 无认证): %v", err)
	}
	if bytes.Equal(got, []byte("secret data")) {
		t.Fatal("错误 key 不应解出明文")
	}
}

func TestAESCFBInvalidKey(t *testing.T) {
	if _, err := NewAES("cfb").Encrypt([]byte("x"), []byte("short")); err == nil {
		t.Fatal("非法 key 应返回 error")
	}
}

// ------------------------- AES CTR -------------------------

func TestAESCTRRoundTrip(t *testing.T) {
	plaintexts := [][]byte{
		[]byte("hello ctr"),
		bytes.Repeat([]byte("y"), 100),
		[]byte(""),
	}
	for _, typeName := range []string{"ctr", "Ctr", CTR} {
		enc := NewAES(typeName, aesIV16)
		for _, p := range plaintexts {
			assertRoundTrip(t, enc.Encrypt, enc.Decrypt, p, aesKey16)
		}
	}
	// 默认计数器
	plain := []byte("default counter")
	assertRoundTrip(t, NewAES("ctr").Encrypt, NewAES("ctr").Decrypt, plain, aesKey16)
}

func TestAESCTRWrongKey(t *testing.T) {
	enc := NewAES("ctr", aesIV16)
	ct, err := enc.Encrypt([]byte("secret"), aesKey16)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	got, err := enc.Decrypt(ct, []byte("abcdefghijklmnop"))
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if bytes.Equal(got, []byte("secret")) {
		t.Fatal("错误 key 不应解出明文")
	}
}

func TestAESCTRInvalidKey(t *testing.T) {
	if _, err := NewAES("ctr", aesIV16).Encrypt([]byte("x"), []byte("short")); err == nil {
		t.Fatal("非法 key 应返回 error")
	}
}

func TestAESCTRBadIVPanics(t *testing.T) {
	// count 长度必须等于块大小, 否则 cipher.NewCTR panic
	if !recoverBool(func() {
		_, _ = NewAES("ctr", []byte("12345678")).Encrypt([]byte("x"), aesKey16)
	}) {
		t.Fatal("短 IV 的 AES-CTR 预期 panic")
	}
	t.Log("注意: AES-CTR 的 iv 长度非法时 panic 而不是返回 error")
}

// ------------------------- DES -------------------------

func TestDESCBCRoundTrip(t *testing.T) {
	plaintexts := [][]byte{
		[]byte("hello des"),
		[]byte("12345678"),
		bytes.Repeat([]byte("d"), 40),
	}
	for _, typeName := range []string{"cbc", "Cbc", CBC} {
		enc := NewDES(typeName, desIV8)
		for _, p := range plaintexts {
			assertRoundTrip(t, enc.Encrypt, enc.Decrypt, p, desKey8)
		}
	}
}

func TestDESCBCDefaultIVPanics(t *testing.T) {
	// BUG: NewDES 默认 iv 是 16 字节, 但 DES 块大小是 8, cipher.NewCBCEncrypter 会 panic
	if !recoverBool(func() {
		_, _ = NewDES("cbc").Encrypt([]byte("hello"), desKey8)
	}) {
		t.Fatal("DES-CBC 默认 iv(16 字节)预期 panic")
	}
	t.Log("BUG 复现: DES-CBC 不传 iv 时 panic (默认 iv 长度 16 != DES 块大小 8)")
}

func TestDESCBCInvalidKeyAndCiphertext(t *testing.T) {
	if _, err := NewDES("cbc", desIV8).Encrypt([]byte("x"), aesKey16); err == nil {
		t.Fatal("非法 DES key 长度应返回 error")
	}
	// 密文长度非 8 的倍数: CryptBlocks panic
	if !recoverBool(func() {
		_, _ = NewDES("cbc", desIV8).Decrypt([]byte{1, 2, 3}, desKey8)
	}) {
		t.Fatal("非法密文长度预期 panic")
	}
}

func TestDESECBShortRoundTrip(t *testing.T) {
	// ≤7 字节明文(单块)时往返正常
	for _, p := range [][]byte{[]byte("hello"), []byte("1234567")} {
		assertRoundTrip(t, NewDES("ecb").Encrypt, NewDES("ecb").Decrypt, p, desKey8)
	}
	// 空串: 填充 8 字节, 解密后去 padding 得到空
	if _, err := NewDES("ecb").Encrypt(nil, desKey8); err != nil {
		t.Logf("DES-ECB 空明文 Encrypt error: %v", err)
	}
}

func TestDESECBLongTextIsBroken(t *testing.T) {
	// 与 AES-ECB 同样的 copy 覆盖 bug, 多块往返失败
	plain := []byte("12345678") // 8 字节 -> 填充成 16 字节(2 块)
	enc := NewDES("ecb")
	ct, err := enc.Encrypt(plain, desKey8)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Logf("BUG 复现: DES-ECB 多块往返 panic: %v", r)
			}
		}()
		got, err := enc.Decrypt(ct, desKey8)
		if err != nil {
			t.Fatalf("Decrypt: %v", err)
		}
		if bytes.Equal(got, plain) {
			t.Log("DES-ECB 多块往返意外成功")
			return
		}
		t.Logf("BUG 复现: DES-ECB 多块往返失败, 明文=%q 解密=%q", plain, got)
	}()
}

func TestDESECBInvalidKey(t *testing.T) {
	if _, err := NewDES("ecb").Encrypt([]byte("x"), aesKey16); err == nil {
		t.Fatal("非法 DES key 长度应返回 error")
	}
}

func TestDESCFBRoundTrip(t *testing.T) {
	plaintexts := [][]byte{[]byte("hello des cfb"), bytes.Repeat([]byte("z"), 50)}
	for _, typeName := range []string{"cfb", "Cfb", CFB} {
		enc := NewDES(typeName)
		for _, p := range plaintexts {
			assertRoundTrip(t, enc.Encrypt, enc.Decrypt, p, desKey8)
		}
	}
}

func TestDESCFBShortCiphertext(t *testing.T) {
	if _, err := NewDES("cfb").Decrypt(nil, desKey8); err == nil {
		t.Fatal("空密文应返回 error")
	}
	if _, err := NewDES("cfb").Decrypt([]byte("1234"), desKey8); err == nil {
		t.Fatal("短密文应返回 error")
	}
}

func TestDESCFBWrongKey(t *testing.T) {
	enc := NewDES("cfb")
	ct, err := enc.Encrypt([]byte("secret"), desKey8)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	got, err := enc.Decrypt(ct, []byte("87654321"))
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if bytes.Equal(got, []byte("secret")) {
		t.Fatal("错误 key 不应解出明文")
	}
}

func TestDESCFBInvalidKey(t *testing.T) {
	if _, err := NewDES("cfb").Encrypt([]byte("x"), []byte("short")); err == nil {
		t.Fatal("非法 key 应返回 error")
	}
}

func TestDESCTRRoundTrip(t *testing.T) {
	plaintexts := [][]byte{[]byte("hello des ctr"), bytes.Repeat([]byte("q"), 33), []byte("")}
	// 显式 8 字节 count
	enc := NewDES("ctr", desIV8)
	for _, p := range plaintexts {
		assertRoundTrip(t, enc.Encrypt, enc.Decrypt, p, desKey8)
	}
	// 默认 count 是 16 字节, getBlock 里会被截断为 8 字节
	plain := []byte("default count")
	assertRoundTrip(t, NewDES("ctr").Encrypt, NewDES("ctr").Decrypt, plain, desKey8)
}

func TestDESCTRInvalidKey(t *testing.T) {
	if _, err := NewDES("ctr", desIV8).Encrypt([]byte("x"), aesKey16); err == nil {
		t.Fatal("非法 DES key 长度应返回 error")
	}
}

func TestNewDESUnknownTypeDefaultsToCBC(t *testing.T) {
	// NewDES 未知类型会 fallback 到 CBC, 且默认 iv 是 16 字节(DES 块大小 8) -> panic
	plain := []byte("fallback des")
	enc := NewDES("unknown")
	var err error
	if recoverBool(func() { _, err = enc.Encrypt(plain, desKey8) }) {
		t.Log("BUG 复现: NewDES 未知类型 fallback CBC + 默认 16 字节 iv, Encrypt panic")
		return
	}
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	t.Log("NewDES(unknown).Encrypt 未 panic")
}

// ------------------------- HMAC / 摘要 / PBKDF2 -------------------------

func TestHmacKnownVectors(t *testing.T) {
	const msg = "The quick brown fox jumps over the lazy dog"
	const key = "key"
	cases := []struct {
		name string
		fn   func(string, string) string
		newH func() hash.Hash
		hex  string
	}{
		{"HmacMD5", HmacMD5, md5.New, "80070713463e7749b90c2dc24911e275"},
		{"HmacSHA1", HmacSHA1, sha1.New, "de7c9b85b8b78aa6bc8a7a36f70a90701c9db4d9"},
		{"HmacSHA256", HmacSHA256, sha256.New, "f7bc83f430538424b13298e6aa6fb143ef4d59a14946175997479dbc2d1a3cd8"},
		{"HmacSHA512", HmacSHA512, sha512.New, "b42af09057bac1e2d41708e48a902e09b5ff7f12ab428a4fe86653c73dd248fb82f948a549f7b791a5b41915ee4d1ec3935357e4e2317250d0372afa2ebeeb3a"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gotB64 := c.fn(msg, key)
			gotBytes, err := base64.StdEncoding.DecodeString(gotB64)
			if err != nil {
				t.Fatalf("%s 返回值不是合法 base64: %q", c.name, gotB64)
			}
			if gotHex := hex.EncodeToString(gotBytes); gotHex != c.hex {
				t.Fatalf("%s = %s, want %s", c.name, gotHex, c.hex)
			}
			// 与标准库独立计算结果比对
			mac := hmac.New(c.newH, []byte(key))
			mac.Write([]byte(msg))
			want := base64.StdEncoding.EncodeToString(mac.Sum(nil))
			if gotB64 != want {
				t.Fatalf("%s = %q, 标准库 = %q", c.name, gotB64, want)
			}
		})
	}
}

func TestHmacEmptyInputs(t *testing.T) {
	// 空 str / 空 key 不应 panic
	for _, fn := range []func(string, string) string{HmacMD5, HmacSHA1, HmacSHA256, HmacSHA512} {
		if out := fn("", ""); out == "" {
			t.Fatal("空输入的 HMAC 输出不应为空")
		}
		if out := fn("abc", ""); out == "" {
			t.Fatal("空 key 的 HMAC 输出不应为空")
		}
	}
}

func TestPBKDF2(t *testing.T) {
	salt := []byte("salt")
	for _, iter := range []int{1, 2, 1000} {
		for _, size := range []int{16, 32, 64} {
			got := PBKDF2([]byte("password"), salt, iter, size)
			want := pbkdf2.Key([]byte("password"), salt, iter, size, sha256.New)
			if !bytes.Equal(got, want) {
				t.Fatalf("PBKDF2(iter=%d,size=%d) 与标准库不一致", iter, size)
			}
			if len(got) != size {
				t.Fatalf("PBKDF2 长度 = %d, want %d", len(got), size)
			}
		}
	}
}
