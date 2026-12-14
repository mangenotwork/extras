package handler

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/mangenotwork/extras/apps/WordHelper/proto"
	"github.com/mangenotwork/extras/apps/WordHelper/service"
)

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func encParam(str, key, iv string) *proto.EncryptParam {
	return &proto.EncryptParam{Str: str, Key: key, Iv: iv}
}

func decParam(str, key, iv string) *proto.DecryptParam {
	return &proto.DecryptParam{Str: str, Key: key, Iv: iv}
}

// ------------------------- 分词/OCR -------------------------

func TestGRPCFenciJieba(t *testing.T) {
	g := &GRPCService{}
	resp, err := g.FenciJieba(context.Background(), &proto.FenciJiebaReq{Str: "我是测试", Type: 2})
	if err != nil {
		t.Fatalf("FenciJieba: %v", err)
	}
	if len(resp.Data) == 0 {
		t.Fatal("FenciJieba 返回空数据")
	}
}

func TestGRPCFenciJiebaInvalidType(t *testing.T) {
	g := &GRPCService{}
	if _, err := g.FenciJieba(context.Background(), &proto.FenciJiebaReq{Str: "x", Type: 0}); err == nil {
		t.Fatal("Type=0 应返回 error")
	}
	if _, err := g.FenciJieba(context.Background(), &proto.FenciJiebaReq{Str: "x", Type: 9}); err == nil {
		t.Fatal("Type=9 应返回 error")
	}
}

func TestGRPCOCRVersion(t *testing.T) {
	g := &GRPCService{}
	resp, err := g.OCRVersion(context.Background(), &proto.OCRVersionReq{})
	if err != nil {
		t.Fatalf("OCRVersion: %v", err)
	}
	if resp.Data != "cgo disabled" {
		t.Fatalf("OCRVersion = %q, want \"cgo disabled\"", resp.Data)
	}
}

func TestGRPCOCRLanguages(t *testing.T) {
	g := &GRPCService{}
	if _, err := g.OCRLanguages(context.Background(), &proto.OCRLangReq{}); err == nil {
		t.Fatal("!cgo 构建下 OCRLanguages 应返回 error")
	}
}

func TestGRPCOCR(t *testing.T) {
	g := &GRPCService{}
	resp, err := g.OCR(context.Background(), &proto.OCRReq{File: makePNG(10, 10), Lang: "eng"})
	if err == nil {
		t.Fatal("!cgo 构建下 OCR 应返回 error")
	}
	if resp.Data != "" {
		t.Fatalf("OCR data = %q, want 空", resp.Data)
	}
}

func TestGRPCOCRBase64Invalid(t *testing.T) {
	g := &GRPCService{}
	if _, err := g.OCRBase64(context.Background(), &proto.OCRBase64Req{Base64Img: "!!!", Lang: "eng"}); err == nil {
		t.Fatal("非法 base64 应返回 error")
	}
}

func TestGRPCOCRBase64Valid(t *testing.T) {
	g := &GRPCService{}
	img := base64.StdEncoding.EncodeToString(makePNG(10, 10))
	_, err := g.OCRBase64(context.Background(), &proto.OCRBase64Req{Base64Img: img, Lang: "eng"})
	if err == nil {
		t.Fatal("!cgo 构建下 OCR 应返回 error")
	}
}

// ------------------------- MD / PDF -------------------------

func TestGRPCMd2Html(t *testing.T) {
	g := &GRPCService{}
	resp, err := g.Md2Html(context.Background(), &proto.Md2HtmlReq{Str: "# T"})
	if err != nil {
		t.Fatalf("Md2Html: %v", err)
	}
	if !strings.Contains(resp.Data, "<h1>T</h1>") {
		t.Fatalf("Md2Html = %q", resp.Data)
	}
}

func TestGRPCPDFInvalidData(t *testing.T) {
	g := &GRPCService{}
	if _, err := g.PDFTxt(context.Background(), &proto.PDFTxtReq{File: []byte("not pdf")}); err == nil {
		t.Fatal("PDFTxt 非法数据应返回 error")
	}
	if _, err := g.PDFRow(context.Background(), &proto.PDFRowReq{File: []byte("not pdf")}); err == nil {
		t.Fatal("PDFRow 非法数据应返回 error")
	}
	if _, err := g.PDFTable(context.Background(), &proto.PDFTableReq{File: []byte("not pdf")}); err == nil {
		t.Fatal("PDFTable 非法数据应返回 error")
	}
}

// ------------------------- 加密/解密 -------------------------

func TestGRPCAESCBC(t *testing.T) {
	g := &GRPCService{}
	key := "1234567890123456"
	iv := "abcdefghijklmnop"
	encResp, err := g.AESCBCEncrypt(context.Background(), &proto.AESCBCEncryptReq{Param: encParam("hello grpc", key, iv)})
	if err != nil {
		t.Fatalf("AESCBCEncrypt: %v", err)
	}
	decResp, err := g.AESCBCDecrypt(context.Background(), &proto.AESCBCDecryptReq{Param: decParam(b64(encResp.Data), key, iv)})
	if err != nil {
		t.Fatalf("AESCBCDecrypt: %v", err)
	}
	if decResp.Data != "hello grpc" {
		t.Fatalf("AES CBC gRPC 往返 = %q", decResp.Data)
	}
}

func TestGRPCAESECB(t *testing.T) {
	g := &GRPCService{}
	key := "1234567890123456"
	encResp, err := g.AESECBEncrypt(context.Background(), &proto.AESECBEncryptReq{Param: encParam("hello", key, "")})
	if err != nil {
		t.Fatalf("AESECBEncrypt: %v", err)
	}
	decResp, err := g.AESECBDecrypt(context.Background(), &proto.AESECBDecryptReq{Param: decParam(b64(encResp.Data), key, "")})
	if err != nil {
		t.Fatalf("AESECBDecrypt: %v", err)
	}
	if decResp.Data != "hello" {
		t.Fatalf("AES ECB gRPC 往返 = %q", decResp.Data)
	}
}

func TestGRPCAESCFB(t *testing.T) {
	g := &GRPCService{}
	key := "1234567890123456"
	encResp, err := g.AESCFBEncrypt(context.Background(), &proto.AESCFBEncryptReq{Param: encParam("hello cfb grpc", key, "")})
	if err != nil {
		t.Fatalf("AESCFBEncrypt: %v", err)
	}
	decResp, err := g.AESCFBDecrypt(context.Background(), &proto.AESCFBDecryptReq{Param: decParam(b64(encResp.Data), key, "")})
	if err != nil {
		t.Fatalf("AESCFBDecrypt: %v", err)
	}
	if decResp.Data != "hello cfb grpc" {
		t.Fatalf("AES CFB gRPC 往返 = %q", decResp.Data)
	}
}

func TestGRPCAESCTR(t *testing.T) {
	g := &GRPCService{}
	key := "1234567890123456"
	iv := "abcdefghijklmnop"
	encResp, err := g.AESCTREncrypt(context.Background(), &proto.AESCTREncryptReq{Param: encParam("hello ctr grpc", key, iv)})
	if err != nil {
		t.Fatalf("AESCTREncrypt: %v", err)
	}
	decResp, err := g.AESCTRDecrypt(context.Background(), &proto.AESCTRDecryptReq{Param: decParam(b64(encResp.Data), key, iv)})
	if err != nil {
		t.Fatalf("AESCTRDecrypt: %v", err)
	}
	if decResp.Data != "hello ctr grpc" {
		t.Fatalf("AES CTR gRPC 往返 = %q", decResp.Data)
	}
}

func TestGRPCDESCBC(t *testing.T) {
	g := &GRPCService{}
	key := "12345678"
	iv := "abcdefgh"
	encResp, err := g.DESCBCEncrypt(context.Background(), &proto.DESCBCEncryptReq{Param: encParam("hello des grpc", key, iv)})
	if err != nil {
		t.Fatalf("DESCBCEncrypt: %v", err)
	}
	decResp, err := g.DESCBCDecrypt(context.Background(), &proto.DESCBCDecryptReq{Param: decParam(encResp.Data, key, iv)})
	if err != nil {
		t.Fatalf("DESCBCDecrypt: %v", err)
	}
	if decResp.Data != "hello des grpc" {
		t.Fatalf("DES CBC gRPC 往返 = %q", decResp.Data)
	}
}

func TestGRPCDESECB(t *testing.T) {
	g := &GRPCService{}
	key := "12345678"
	encResp, err := g.DESECBEncrypt(context.Background(), &proto.DESECBEncryptReq{Param: encParam("hi", key, "")})
	if err != nil {
		t.Fatalf("DESECBEncrypt: %v", err)
	}
	decResp, err := g.DESECBDecrypt(context.Background(), &proto.DESECBDecryptReq{Param: decParam(encResp.Data, key, "")})
	if err != nil {
		t.Fatalf("DESECBDecrypt: %v", err)
	}
	if decResp.Data != "hi" {
		t.Fatalf("DES ECB gRPC 往返 = %q", decResp.Data)
	}
}

func TestGRPCDESCFB(t *testing.T) {
	g := &GRPCService{}
	key := "12345678"
	encResp, err := g.DESCFBEncrypt(context.Background(), &proto.DESCFBEncryptReq{Param: encParam("hello des cfb", key, "")})
	if err != nil {
		t.Fatalf("DESCFBEncrypt: %v", err)
	}
	decResp, err := g.DESCFBDecrypt(context.Background(), &proto.DESCFBDecryptReq{Param: decParam(encResp.Data, key, "")})
	if err != nil {
		t.Fatalf("DESCFBDecrypt: %v", err)
	}
	if decResp.Data != "hello des cfb" {
		t.Fatalf("DES CFB gRPC 往返 = %q", decResp.Data)
	}
}

func TestGRPCDESCTR(t *testing.T) {
	g := &GRPCService{}
	key := "12345678"
	iv := "abcdefgh"
	encResp, err := g.DESCTREncrypt(context.Background(), &proto.DESCTREncryptReq{Param: encParam("hello des ctr", key, iv)})
	if err != nil {
		t.Fatalf("DESCTREncrypt: %v", err)
	}
	decResp, err := g.DESCTRDecrypt(context.Background(), &proto.DESCTRDecryptReq{Param: decParam(encResp.Data, key, iv)})
	if err != nil {
		t.Fatalf("DESCTRDecrypt: %v", err)
	}
	if decResp.Data != "hello des ctr" {
		t.Fatalf("DES CTR gRPC 往返 = %q", decResp.Data)
	}
}

func TestGRPCHmac(t *testing.T) {
	g := &GRPCService{}
	check := func(name, got, want string) {
		if got != want {
			t.Fatalf("%s = %q, want %q", name, got, want)
		}
	}
	respMd5, err := g.HmacMd5(context.Background(), &proto.HmacMd5Req{Str: "hello", Key: "secret"})
	if err != nil {
		t.Fatalf("HmacMd5: %v", err)
	}
	check("HmacMd5", respMd5.Data, service.HmacMD5("hello", "secret"))

	respSha1, err := g.HmacSha1(context.Background(), &proto.HmacSha1Req{Str: "hello", Key: "secret"})
	if err != nil {
		t.Fatalf("HmacSha1: %v", err)
	}
	check("HmacSha1", respSha1.Data, service.HmacSHA1("hello", "secret"))

	respSha256, err := g.HmacSha256(context.Background(), &proto.HmacSha256Req{Str: "hello", Key: "secret"})
	if err != nil {
		t.Fatalf("HmacSha256: %v", err)
	}
	check("HmacSha256", respSha256.Data, service.HmacSHA256("hello", "secret"))

	respSha512, err := g.HmacSha512(context.Background(), &proto.HmacSha512Req{Str: "hello", Key: "secret"})
	if err != nil {
		t.Fatalf("HmacSha512: %v", err)
	}
	check("HmacSha512", respSha512.Data, service.HmacSHA512("hello", "secret"))
}
