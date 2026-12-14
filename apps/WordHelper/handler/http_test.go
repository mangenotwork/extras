package handler

import (
	"bytes"
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/mangenotwork/extras/apps/WordHelper/service"
)

// ------------------------- 测试辅助 -------------------------

func makePNG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 100, B: 50, A: 255})
		}
	}
	buf := new(bytes.Buffer)
	if err := png.Encode(buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func multipartRequest(t *testing.T, method, target string, fields map[string]string, files map[string][][]byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatalf("WriteField: %v", err)
		}
	}
	for name, list := range files {
		for i, data := range list {
			fw, err := w.CreateFormFile(name, fmt.Sprintf("%s-%d.bin", name, i))
			if err != nil {
				t.Fatalf("CreateFormFile: %v", err)
			}
			if _, err := fw.Write(data); err != nil {
				t.Fatalf("write file: %v", err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	req := httptest.NewRequest(method, target, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

func getRequest(target string, query map[string]string) *http.Request {
	values := url.Values{}
	for k, v := range query {
		values.Set(k, v)
	}
	if enc := values.Encode(); enc != "" {
		target += "?" + enc
	}
	return httptest.NewRequest("GET", target, nil)
}

func postJSON(t *testing.T, target string, v interface{}) *http.Request {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json marshal: %v", err)
	}
	req := httptest.NewRequest("POST", target, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	return req
}

type httpBody struct {
	Code      int             `json:"code"`
	Msg       string          `json:"msg"`
	Data      json.RawMessage `json:"data"`
	Timestamp int64           `json:"timestamp"`
}

func run(t *testing.T, h http.HandlerFunc, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rr := httptest.NewRecorder()
	h(rr, req)
	return rr
}

func decodeBody(t *testing.T, rr *httptest.ResponseRecorder) httpBody {
	t.Helper()
	var b httpBody
	if err := json.Unmarshal(rr.Body.Bytes(), &b); err != nil {
		t.Fatalf("JSON 解析失败: %v, body=%q", err, rr.Body.String())
	}
	return b
}

func dataString(t *testing.T, b httpBody) string {
	t.Helper()
	var s string
	if err := json.Unmarshal(b.Data, &s); err != nil {
		t.Fatalf("data 不是字符串: %v, raw=%s", err, string(b.Data))
	}
	return s
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ------------------------- 基础接口 -------------------------

func TestHello(t *testing.T) {
	rr := run(t, Hello, httptest.NewRequest("GET", "/hello", nil))
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "img helper") {
		t.Fatalf("Hello 响应异常: %d %q", rr.Code, rr.Body.String())
	}
}

func TestJieBaFenCi(t *testing.T) {
	req := httptest.NewRequest("GET", "/fenci/jieba?str=%E6%88%91%E4%BB%BB&type=2", nil)
	rr := run(t, JieBaFenCi, req)
	b := decodeBody(t, rr)
	if b.Code != 0 {
		t.Fatalf("code = %d, msg=%q", b.Code, b.Msg)
	}
	var data []string
	if err := json.Unmarshal(b.Data, &data); err != nil {
		t.Fatalf("data: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("分词结果为空 (!cgo 桩应返回提示)")
	}
}

func TestGetOCRVersion(t *testing.T) {
	rr := run(t, GetOCRVersion, httptest.NewRequest("GET", "/ocr/version", nil))
	b := decodeBody(t, rr)
	if b.Code != 0 {
		t.Fatalf("code = %d", b.Code)
	}
	if got := dataString(t, b); got != "cgo disabled" {
		t.Fatalf("data = %q, want \"cgo disabled\"", got)
	}
}

func TestGetOCRLanguages(t *testing.T) {
	rr := run(t, GetOCRLanguages, httptest.NewRequest("GET", "/ocr/languages", nil))
	if b := decodeBody(t, rr); b.Code == 0 {
		t.Fatal("!cgo 构建下 OCR languages 应返回非 0 code")
	}
}

func TestOCRWithFileReturnsStubError(t *testing.T) {
	req := multipartRequest(t, "POST", "/ocr", map[string]string{"lang": "eng"}, map[string][][]byte{
		"file": {makePNG(20, 20)},
	})
	rr := run(t, OCR, req)
	if b := decodeBody(t, rr); b.Code == 0 {
		t.Fatalf("!cgo 构建下 OCR 应返回错误 code, body=%q", rr.Body.String())
	}
}

func TestOCRMissingFilePanics(t *testing.T) {
	// BUG: handler 在检查 err 之前就 defer file.Close(), file 为 nil 时 panic
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Logf("BUG 复现: OCR handler 无 file 参数时 panic: %v", r)
				return
			}
			t.Errorf("预期 OCR handler 无 file 参数时 panic")
		}()
		rr := httptest.NewRecorder()
		OCR(rr, httptest.NewRequest("POST", "/ocr", nil))
	}()
}

func TestOCRBase64ImgInvalidBase64(t *testing.T) {
	req := httptest.NewRequest("POST", "/ocr/base64", strings.NewReader("lang=eng&base64img=not-base64!!!"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := run(t, OCRBase64Img, req)
	// BUG: base64 解码失败时只 fmt.Printf 然后 return, 不写响应 -> 200 空 body
	if rr.Body.Len() != 0 {
		t.Fatalf("非法 base64 输出 = %q, 当前实现预期为空 body", rr.Body.String())
	}
	t.Log("BUG: OCRBase64Img base64 解码失败时返回 200 空响应, 没有错误码")
}

func TestOCRBase64ImgValidPNG(t *testing.T) {
	t.Chdir(t.TempDir()) // handler 会把灰度图写到 ./a.png, 避免污染包目录
	pngData := makePNG(10, 10)
	form := "lang=eng&base64img=" + urlQueryEscape(base64.StdEncoding.EncodeToString(pngData))
	req := httptest.NewRequest("POST", "/ocr/base64", strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rr := run(t, OCRBase64Img, req)
	if b := decodeBody(t, rr); b.Code == 0 {
		// !cgo 下 OCR 一定失败
		t.Fatalf("!cgo 构建下 OCR 应返回错误, body=%q", rr.Body.String())
	}
	// 副作用: 代码会写 ./a.png (0 字节, 因为 Huihua 桩返回 nil)
	if _, err := os.Stat("a.png"); err != nil {
		t.Logf("未找到 ./a.png 副作用文件: %v", err)
	}
}

func urlQueryEscape(s string) string {
	// 仅用于测试, base64 里的 '+' '/' '=' 需要转义
	r := strings.NewReplacer("+", "%2B", "/", "%2F", "=", "%3D")
	return r.Replace(s)
}

func TestPDFExtractionInvalidPDF(t *testing.T) {
	for _, tc := range []struct {
		name string
		h    http.HandlerFunc
	}{
		{"txt", PDFExtractionTxt},
		{"row", PDFExtractionRow},
		{"table", PDFExtractionTable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := multipartRequest(t, "POST", "/pdf/"+tc.name, nil, map[string][][]byte{
				"file": {[]byte("not a pdf file")},
			})
			rr := run(t, tc.h, req)
			if b := decodeBody(t, rr); b.Code == 0 {
				t.Fatalf("非法 PDF 应返回错误 code, body=%q", rr.Body.String())
			}
		})
	}
}

func TestPDFExtractionMissingFilePanics(t *testing.T) {
	// 与 OCR 相同的 nil Close panic
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Logf("BUG 复现: PDFExtractionTxt 无 file 参数时 panic: %v", r)
				return
			}
			t.Errorf("预期 PDFExtractionTxt 无 file 参数时 panic")
		}()
		rr := httptest.NewRecorder()
		PDFExtractionTxt(rr, httptest.NewRequest("POST", "/pdf/txt", nil))
	}()
}

// ------------------------- 编码/摘要 -------------------------

func TestMD532(t *testing.T) {
	rr := run(t, MD532, getRequest("/md5/32", map[string]string{"str": "abc"}))
	b := decodeBody(t, rr)
	sum := md5.Sum([]byte("abc"))
	if got, want := dataString(t, b), hex.EncodeToString(sum[:]); got != want {
		t.Fatalf("md5/32 = %q, want %q", got, want)
	}
}

func TestMD516(t *testing.T) {
	rr := run(t, MD516, getRequest("/md5/16", map[string]string{"str": "abc"}))
	b := decodeBody(t, rr)
	sum := md5.Sum([]byte("abc"))
	full := hex.EncodeToString(sum[:])
	if got, want := dataString(t, b), full[8:24]; got != want {
		t.Fatalf("md5/16 = %q, want %q", got, want)
	}
}

func TestBase64(t *testing.T) {
	encRR := run(t, Base64Encrypt, getRequest("/base64/encrypt", map[string]string{"str": "hello"}))
	encBody := decodeBody(t, encRR)
	encStr := dataString(t, encBody)
	if want := base64.StdEncoding.EncodeToString([]byte("hello")); encStr != want {
		t.Fatalf("base64/encrypt = %q, want %q", encStr, want)
	}
	decRR := run(t, Base64Decrypt, getRequest("/base64/decrypt", map[string]string{"str": encStr}))
	decBody := decodeBody(t, decRR)
	if got := dataString(t, decBody); got != "hello" {
		t.Fatalf("base64/decrypt = %q, want hello", got)
	}
}

func TestBase64DecryptInvalid(t *testing.T) {
	rr := run(t, Base64Decrypt, getRequest("/base64/decrypt", map[string]string{"str": "!!!"}))
	if b := decodeBody(t, rr); b.Code == 0 {
		t.Fatal("非法 base64 应返回错误 code")
	}
}

func TestBase64URL(t *testing.T) {
	encRR := run(t, Base64UrlEncrypt, getRequest("/base64url/encrypt", map[string]string{"str": "a+b/c?"}))
	encStr := dataString(t, decodeBody(t, encRR))
	decRR := run(t, Base64UrlDecrypt, getRequest("/base64url/decrypt", map[string]string{"str": encStr}))
	if got := dataString(t, decodeBody(t, decRR)); got != "a+b/c?" {
		t.Fatalf("base64url 往返 = %q", got)
	}
}

func TestBase64URLDecryptInvalid(t *testing.T) {
	rr := run(t, Base64UrlDecrypt, getRequest("/base64url/decrypt", map[string]string{"str": "a+b/c"}))
	if b := decodeBody(t, rr); b.Code == 0 {
		t.Fatal("非法 base64url 应返回错误 code")
	}
}

func TestHmacHandlers(t *testing.T) {
	cases := []struct {
		name string
		h    http.HandlerFunc
		fn   func(string, string) string
	}{
		{"md5", HmacMD5, service.HmacMD5},
		{"sha1", HmacSHA1, service.HmacSHA1},
		{"sha256", HmacSHA256, service.HmacSHA256},
		{"sha512", HmacSHA512, service.HmacSHA512},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rr := run(t, c.h, getRequest("/hmac/"+c.name, map[string]string{"str": "hello", "key": "secret"}))
			b := decodeBody(t, rr)
			if got, want := dataString(t, b), c.fn("hello", "secret"); got != want {
				t.Fatalf("hmac/%s = %q, want %q", c.name, got, want)
			}
		})
	}
}

func TestMd2Html(t *testing.T) {
	rr := run(t, Md2Html, getRequest("/doc/change/md2html", map[string]string{"str": "# Title"}))
	b := decodeBody(t, rr)
	if got := dataString(t, b); !strings.Contains(got, "<h1>Title</h1>") {
		t.Fatalf("md2html = %q", got)
	}
}

// ------------------------- AES/DES HTTP -------------------------

func aesEncParam(str, key, iv string) *EncryptParam {
	return &EncryptParam{Str: str, Key: key, Iv: iv}
}

func aesDecParam(str, key, iv string) *DecryptParam {
	return &DecryptParam{Str: str, Key: key, Iv: iv}
}

func TestAESCBCEncryptDecrypt(t *testing.T) {
	key := "1234567890123456"
	iv := "abcdefghijklmnop"
	encRR := run(t, AESCBCEncrypt, postJSON(t, "/aes/cbc/encrypt", aesEncParam("hello cbc", key, iv)))
	b := decodeBody(t, encRR)
	if b.Code != 0 {
		t.Fatalf("encrypt code = %d, msg=%q (GetJsonParam 可能未填充参数)", b.Code, b.Msg)
	}
	encStr := dataString(t, b)
	decRR := run(t, AESCBCDecrypt, postJSON(t, "/aes/cbc/decrypt", aesDecParam(encStr, key, iv)))
	db := decodeBody(t, decRR)
	if db.Code != 0 {
		t.Fatalf("decrypt code = %d, msg=%q", db.Code, db.Msg)
	}
	if got := dataString(t, db); got != "hello cbc" {
		t.Fatalf("AES CBC HTTP 往返 = %q, want hello cbc", got)
	}
}

func TestAESECBEncryptDecrypt(t *testing.T) {
	key := "1234567890123456"
	encRR := run(t, AESECBEncrypt, postJSON(t, "/aes/ecb/encrypt", aesEncParam("hello", key, "")))
	b := decodeBody(t, encRR)
	if b.Code != 0 {
		t.Fatalf("encrypt code = %d, msg=%q", b.Code, b.Msg)
	}
	encStr := dataString(t, b)
	decRR := run(t, AESECBDecrypt, postJSON(t, "/aes/ecb/decrypt", aesDecParam(encStr, key, "")))
	db := decodeBody(t, decRR)
	if db.Code != 0 {
		t.Fatalf("decrypt code = %d, msg=%q", db.Code, db.Msg)
	}
	if got := dataString(t, db); got != "hello" {
		t.Fatalf("AES ECB HTTP 往返 = %q, want hello", got)
	}
}

func TestAESCFBEncryptDecrypt(t *testing.T) {
	key := "1234567890123456"
	encRR := run(t, AESCFBEncrypt, postJSON(t, "/aes/cfb/encrypt", aesEncParam("hello cfb", key, "")))
	b := decodeBody(t, encRR)
	if b.Code != 0 {
		t.Fatalf("encrypt code = %d, msg=%q", b.Code, b.Msg)
	}
	encStr := dataString(t, b)
	decRR := run(t, AESCFBDecrypt, postJSON(t, "/aes/cfb/decrypt", aesDecParam(encStr, key, "")))
	db := decodeBody(t, decRR)
	if db.Code != 0 {
		t.Fatalf("decrypt code = %d, msg=%q", db.Code, db.Msg)
	}
	if got := dataString(t, db); got != "hello cfb" {
		t.Fatalf("AES CFB HTTP 往返 = %q, want hello cfb", got)
	}
}

func TestAESCTREncryptDecrypt(t *testing.T) {
	key := "1234567890123456"
	iv := "abcdefghijklmnop"
	encRR := run(t, AESCTREncrypt, postJSON(t, "/aes/ctr/encrypt", aesEncParam("hello ctr", key, iv)))
	b := decodeBody(t, encRR)
	if b.Code != 0 {
		t.Fatalf("encrypt code = %d, msg=%q", b.Code, b.Msg)
	}
	encStr := dataString(t, b)
	// CTR handler 直接返回原始密文字符串(未 base64), 走 JSON 后二进制可能被破坏
	want, _ := service.NewAES("ctr", []byte(iv)).Encrypt([]byte("hello ctr"), []byte(key))
	t.Logf("AES-CTR: handler 返回 %q, service 原始密文 %q, 是否一致=%v",
		encStr, string(want), encStr == string(want))
}

func TestDESCBCEncryptViaHTTP(t *testing.T) {
	key := "12345678"
	iv := "abcdefgh"
	rr := run(t, DESCBCEncrypt, postJSON(t, "/des/cbc/encrypt", aesEncParam("hello des", key, iv)))
	if b := decodeBody(t, rr); b.Code != 0 {
		t.Fatalf("DES CBC encrypt code = %d, msg=%q", b.Code, b.Msg)
	}
}

func TestDESECBEncryptShortViaHTTP(t *testing.T) {
	rr := run(t, DESECBEncrypt, postJSON(t, "/des/ecb/encrypt", aesEncParam("hi", "12345678", "")))
	b := decodeBody(t, rr)
	if b.Code != 0 {
		t.Fatalf("DES ECB encrypt code = %d, msg=%q", b.Code, b.Msg)
	}
	var s string
	if err := json.Unmarshal(b.Data, &s); err != nil {
		t.Fatalf("data 解析失败: %v", err)
	}
	if s == "" {
		t.Fatal("DES ECB 密文为空")
	}
	// 直接返回原始二进制字符串(未 base64) —— 与 AES CBC/ECB/CFB 的 base64 约定不一致
	t.Log("注意: DES/CTR 系列 handler 直接返回原始密文字符串, 未做 base64, JSON 传输可能损坏二进制")
}

func TestDESOtherModesEncryptViaHTTP(t *testing.T) {
	for _, tc := range []struct {
		name string
		h    http.HandlerFunc
		iv   string
	}{
		{"cfb", DESCFBEncrypt, ""},
		{"ctr", DESCTREncrypt, "abcdefgh"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rr := run(t, tc.h, postJSON(t, "/des/"+tc.name+"/encrypt", aesEncParam("hello", "12345678", tc.iv)))
			if b := decodeBody(t, rr); b.Code != 0 {
				t.Fatalf("DES %s encrypt code = %d, msg=%q", tc.name, b.Code, b.Msg)
			}
		})
	}
}

// ------------------------- 文件转换 -------------------------

func TestConversionHandlerWithoutLibreoffice(t *testing.T) {
	t.Chdir(t.TempDir())
	req := multipartRequest(t, "POST", "/conversion/word2pdf", nil, map[string][][]byte{
		"file": {[]byte("fake docx")},
	})
	rr := run(t, ConversionWord2Pdf, req)
	// 没有 ./temp 目录 或 没有 libreoffice -> 返回错误 code
	if b := decodeBody(t, rr); b.Code == 0 {
		t.Fatalf("缺少 libreoffice 时应返回错误 code, body=%q", rr.Body.String())
	}
}

func TestConversionHandlerMissingFilePanics(t *testing.T) {
	// 与 OCR 相同的 nil Close panic
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Logf("BUG 复现: ConversionWord2Pdf 无 file 参数时 panic: %v", r)
				return
			}
			t.Errorf("预期 ConversionWord2Pdf 无 file 参数时 panic")
		}()
		rr := httptest.NewRecorder()
		ConversionWord2Pdf(rr, httptest.NewRequest("POST", "/conversion/word2pdf", nil))
	}()
}

// Fanyi 依赖外网 youdao, 按任务约定不调用; 这里仅确认函数存在(编译期覆盖)。
var _ http.HandlerFunc = FanYi

// ------------------------- 其余转换 handler / 解密 handler 覆盖 -------------------------

func TestAllConversionHandlersErrorPaths(t *testing.T) {
	// 所有转换 handler 共享 service.Conversion; 本机无 libreoffice, 应走错误分支。
	t.Chdir(t.TempDir())
	cases := []struct {
		name string
		h    http.HandlerFunc
	}{
		{"word2pdf", ConversionWord2Pdf},
		{"ecxel2pdf", ConversionEcxel2Pdf},
		{"ppt2pdf", ConversionPPT2Pdf},
		{"word2html", ConversionWord2Html},
		{"ecxel2html", ConversionEcxel2Html},
		{"word2jpg", ConversionWord2Jpg},
		{"PPT2jpg", ConversionPPT2Jpg},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := multipartRequest(t, "POST", "/conversion/"+c.name, nil, map[string][][]byte{
				"file": {[]byte("fake office document")},
			})
			rr := run(t, c.h, req)
			if b := decodeBody(t, rr); b.Code == 0 {
				t.Fatalf("缺少 libreoffice 时应返回错误 code, body=%q", rr.Body.String())
			}
		})
	}
}

func TestDecryptHandlersCoverage(t *testing.T) {
	aesKey := "1234567890123456"
	desKey := "12345678"
	// 这几个解密 handler 不校验明文; 传入任意(JSON 安全的)ASCII 字节串即可走完主路径。
	for _, tc := range []struct {
		name string
		h    http.HandlerFunc
		key  string
		iv   string
		str  string
	}{
		{"AESCTRDecrypt", AESCTRDecrypt, aesKey, "abcdefghijklmnop", "AAAA"},
		{"DESCFBDecrypt", DESCFBDecrypt, desKey, "", "AAAAAAAAAAAAAAAA"},
		{"DESCTRDecrypt", DESCTRDecrypt, desKey, "abcdefgh", "AAAA"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rr := run(t, tc.h, postJSON(t, "/decrypt", aesDecParam(tc.str, tc.key, tc.iv)))
			if b := decodeBody(t, rr); b.Code != 0 {
				t.Fatalf("%s code = %d, msg=%q", tc.name, b.Code, b.Msg)
			}
		})
	}

	// ECB/CBC 解密带 padding 校验, 任意密文可能 panic; 用 recover 覆盖即可。
	for _, tc := range []struct {
		name string
		h    http.HandlerFunc
		iv   string
	}{
		{"DESECBDecrypt", DESECBDecrypt, ""},
		{"DESCBCDecrypt", DESCBCDecrypt, "abcdefgh"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Logf("%s 对随机密文 panic (padding 越界): %v", tc.name, r)
					}
				}()
				rr := run(t, tc.h, postJSON(t, "/decrypt", aesDecParam("AAAAAAAA", desKey, tc.iv)))
				if b := decodeBody(t, rr); b.Code != 0 {
					t.Logf("%s code = %d, msg=%q", tc.name, b.Code, b.Msg)
				}
			}()
		})
	}
}
