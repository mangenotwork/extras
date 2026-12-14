package handler

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/mangenotwork/extras/apps/ImgHelper/service"
	"github.com/mangenotwork/extras/common/conf"
)

// TestMain: watermark/txt2img handler 依赖 service 包里的全局 fontTTF,
// 因此切到模块根目录（含 ttf/）并初始化字体。
func TestMain(m *testing.M) {
	if err := os.Chdir(".."); err != nil {
		fmt.Println("chdir to module root failed:", err)
		os.Exit(1)
	}
	conf.Arg.TTF = "/ttf/Alibaba-PuHuiTi-Heavy.ttf"
	service.FontTTFInit()
	os.Exit(m.Run())
}

// ------------------------- 测试辅助 -------------------------

func newPNG(w, h int, c color.Color) []byte {
	if c == nil {
		c = color.RGBA{R: 200, G: 100, B: 50, A: 255}
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	buf := new(bytes.Buffer)
	if err := png.Encode(buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func newJPEG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 200, G: 100, B: 50, A: 255})
		}
	}
	buf := new(bytes.Buffer)
	if err := jpeg.Encode(buf, img, &jpeg.Options{Quality: 90}); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

// multipartRequest 构造 multipart/form-data 请求（同名文件字段可有多个）。
func multipartRequest(t *testing.T, method, target string, fields map[string]string, files map[string][][]byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatalf("WriteField %s: %v", k, err)
		}
	}
	for name, list := range files {
		for i, data := range list {
			fw, err := w.CreateFormFile(name, fmt.Sprintf("%s-%d.png", name, i))
			if err != nil {
				t.Fatalf("CreateFormFile: %v", err)
			}
			if _, err := fw.Write(data); err != nil {
				t.Fatalf("write file: %v", err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	req := httptest.NewRequest(method, target, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

func formRequest(t *testing.T, method, target string, fields map[string]string) *http.Request {
	t.Helper()
	form := url.Values{}
	for k, v := range fields {
		form.Set(k, v)
	}
	if method == "GET" {
		req := httptest.NewRequest(method, target+"?"+form.Encode(), nil)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return req
	}
	req := httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

func run(t *testing.T, h http.HandlerFunc, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rr := httptest.NewRecorder()
	h(rr, req)
	return rr
}

type httpBody struct {
	Code      int             `json:"code"`
	Msg       string          `json:"msg"`
	Data      json.RawMessage `json:"data"`
	Timestamp int64           `json:"timestamp"`
}

func decodeBody(t *testing.T, rr *httptest.ResponseRecorder) httpBody {
	t.Helper()
	var b httpBody
	if err := json.Unmarshal(rr.Body.Bytes(), &b); err != nil {
		t.Fatalf("JSON 解析失败: %v, body=%q", err, rr.Body.String())
	}
	return b
}

func decodeOutImage(t *testing.T, data []byte) (image.Image, string) {
	t.Helper()
	if len(data) == 0 {
		t.Fatal("输出图片为空")
	}
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("输出图片解码失败: %v (len=%d)", err, len(data))
	}
	return img, format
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
	if rr.Code != 200 {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "img helper") {
		t.Fatalf("响应内容不符合预期: %q", rr.Body.String())
	}
}

func TestQRCode(t *testing.T) {
	rr := run(t, QRCode, formRequest(t, "GET", "/qrcode", map[string]string{"value": "hello"}))
	img, format := decodeOutImage(t, rr.Body.Bytes())
	if format != "png" {
		t.Fatalf("格式 = %q, want png", format)
	}
	if img.Bounds().Dx() != 256 {
		t.Fatalf("宽度 = %d, want 256", img.Bounds().Dx())
	}
}

func TestQRCodeMissingValue(t *testing.T) {
	rr := run(t, QRCode, httptest.NewRequest("GET", "/qrcode", nil))
	if b := decodeBody(t, rr); b.Code != 1001 {
		t.Fatalf("code = %d, want 1001", b.Code)
	}
}

func TestBarcode(t *testing.T) {
	rr := run(t, Barcode, formRequest(t, "GET", "/barcode", map[string]string{"value": "123456789012"}))
	img, format := decodeOutImage(t, rr.Body.Bytes())
	if format != "png" {
		t.Fatalf("格式 = %q, want png", format)
	}
	if img.Bounds().Dx() != 350 || img.Bounds().Dy() != 70 {
		t.Fatalf("尺寸 = %dx%d, want 350x70", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestBarcodeMissingValue(t *testing.T) {
	rr := run(t, Barcode, httptest.NewRequest("GET", "/barcode", nil))
	if b := decodeBody(t, rr); b.Code != 1001 {
		t.Fatalf("code = %d, want 1001", b.Code)
	}
}

func TestRecognitionStubs(t *testing.T) {
	// 这两个 handler 是未实现的空函数, 只返回 200 空 body
	rr := run(t, QRCodeRecognition, httptest.NewRequest("GET", "/qrcode/recognition", nil))
	if rr.Code != 200 || rr.Body.Len() != 0 {
		t.Fatalf("QRCodeRecognition 响应 = %d, body len=%d", rr.Code, rr.Body.Len())
	}
	rr = run(t, BarcodeRecognition, httptest.NewRequest("GET", "/barcode/recognition", nil))
	if rr.Code != 200 || rr.Body.Len() != 0 {
		t.Fatalf("BarcodeRecognition 响应 = %d, body len=%d", rr.Code, rr.Body.Len())
	}
}

// ------------------------- 图片信息/压缩 -------------------------

func TestImageInfo(t *testing.T) {
	req := multipartRequest(t, "POST", "/image/info", nil, map[string][][]byte{
		"file": {newPNG(40, 30, nil)},
	})
	rr := run(t, ImageInfo, req)
	b := decodeBody(t, rr)
	if b.Code != 0 {
		t.Fatalf("code = %d, msg=%q", b.Code, b.Msg)
	}
	var info ImageInfoBody
	if err := json.Unmarshal(b.Data, &info); err != nil {
		t.Fatalf("data 解析失败: %v", err)
	}
	if info.Width != 40 || info.Height != 30 {
		t.Fatalf("宽高 = %d×%d, want 40×30", info.Width, info.Height)
	}
	if info.Type != "png" {
		t.Fatalf("类型 = %q, want png", info.Type)
	}
	if info.Name == "" || info.Size == 0 {
		t.Fatalf("name/size 异常: %q %d", info.Name, info.Size)
	}
}

func TestImageInfoMissingFile(t *testing.T) {
	rr := run(t, ImageInfo, httptest.NewRequest("POST", "/image/info", nil))
	if b := decodeBody(t, rr); b.Code != 2001 {
		t.Fatalf("code = %d, want 2001", b.Code)
	}
}

func TestImageCompress(t *testing.T) {
	req := multipartRequest(t, "POST", "/image/compress", map[string]string{"level": "2"}, map[string][][]byte{
		"file": {newPNG(100, 80, nil)},
	})
	rr := run(t, ImageCompress, req)
	img, format := decodeOutImage(t, rr.Body.Bytes())
	if format != "png" {
		t.Fatalf("格式 = %q, want png", format)
	}
	// width=100/2=50, height=0 时保持比例 -> 40
	if img.Bounds().Dx() != 50 || img.Bounds().Dy() != 40 {
		t.Fatalf("压缩后尺寸 = %dx%d, want 50x40", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestImageCompressJPEG(t *testing.T) {
	req := multipartRequest(t, "POST", "/image/compress", map[string]string{"level": "4"}, map[string][][]byte{
		"file": {newJPEG(100, 80)},
	})
	rr := run(t, ImageCompress, req)
	img, format := decodeOutImage(t, rr.Body.Bytes())
	if format != "jpeg" {
		t.Fatalf("格式 = %q, want jpeg", format)
	}
	if img.Bounds().Dx() != 25 || img.Bounds().Dy() != 20 {
		t.Fatalf("压缩后尺寸 = %dx%d, want 25x20", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestImageCompressMissingFile(t *testing.T) {
	rr := run(t, ImageCompress, httptest.NewRequest("POST", "/image/compress", nil))
	if b := decodeBody(t, rr); b.Code != 2001 {
		t.Fatalf("code = %d, want 2001", b.Code)
	}
}

func TestImageCompressBase64(t *testing.T) {
	req := multipartRequest(t, "POST", "/image/compress/base64", map[string]string{"level": "4"}, map[string][][]byte{
		"file": {newPNG(100, 80, nil)},
	})
	rr := run(t, ImageCompressBase64, req)
	body := rr.Body.String()
	const prefix = "data:image/png;base64,"
	if !strings.HasPrefix(body, prefix) {
		t.Fatalf("响应不是 base64 data URL: %q", body[:minInt(len(body), 60)])
	}
	raw, err := base64.StdEncoding.DecodeString(body[len(prefix):])
	if err != nil {
		t.Fatalf("base64 解码失败: %v", err)
	}
	img, format := decodeOutImage(t, raw)
	if format != "png" {
		t.Fatalf("格式 = %q", format)
	}
	if img.Bounds().Dx() != 25 || img.Bounds().Dy() != 20 {
		t.Fatalf("尺寸 = %dx%d, want 25x20", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestImageCompressBase64MissingFile(t *testing.T) {
	rr := run(t, ImageCompressBase64, httptest.NewRequest("POST", "/image/compress/base64", nil))
	if b := decodeBody(t, rr); b.Code != 2001 {
		t.Fatalf("code = %d, want 2001", b.Code)
	}
}

// ------------------------- 水印 -------------------------

func TestWatermarkTxt(t *testing.T) {
	req := multipartRequest(t, "POST", "/watermark/txt", map[string]string{
		"txt":       "hello",
		"color":     "#FF0000",
		"font_size": "20",
		"dpi":       "72",
		"position":  "1",
	}, map[string][][]byte{"file": {newPNG(200, 150, nil)}})
	rr := run(t, WatermarkTxt, req)
	img, format := decodeOutImage(t, rr.Body.Bytes())
	if format != "png" {
		t.Fatalf("格式 = %q, want png", format)
	}
	if img.Bounds().Dx() != 200 || img.Bounds().Dy() != 150 {
		t.Fatalf("尺寸 = %dx%d, want 200x150", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestWatermarkTxtMissingFile(t *testing.T) {
	rr := run(t, WatermarkTxt, httptest.NewRequest("POST", "/watermark/txt", nil))
	if b := decodeBody(t, rr); b.Code != 2001 {
		t.Fatalf("code = %d, want 2001", b.Code)
	}
}

func TestWatermarkTxtMissingTxt(t *testing.T) {
	req := multipartRequest(t, "POST", "/watermark/txt", nil, map[string][][]byte{"file": {newPNG(20, 20, nil)}})
	rr := run(t, WatermarkTxt, req)
	if b := decodeBody(t, rr); b.Code != 2001 {
		t.Fatalf("code = %d, want 2001", b.Code)
	}
}

func TestWatermarkLogo(t *testing.T) {
	req := multipartRequest(t, "POST", "/watermark/img", nil, map[string][][]byte{
		"file": {newPNG(100, 100, nil)},
		"logo": {newPNG(20, 20, color.RGBA{R: 255, A: 255})},
	})
	rr := run(t, WatermarkLogo, req)
	img, format := decodeOutImage(t, rr.Body.Bytes())
	if format != "png" {
		t.Fatalf("格式 = %q, want png", format)
	}
	if img.Bounds().Dx() != 100 || img.Bounds().Dy() != 100 {
		t.Fatalf("尺寸 = %dx%d, want 100x100", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestWatermarkLogoMissingLogo(t *testing.T) {
	req := multipartRequest(t, "POST", "/watermark/img", nil, map[string][][]byte{
		"file": {newPNG(20, 20, nil)},
	})
	rr := run(t, WatermarkLogo, req)
	if b := decodeBody(t, rr); b.Code != 2001 {
		t.Fatalf("code = %d, want 2001", b.Code)
	}
}

func TestTxt2Img(t *testing.T) {
	rr := run(t, Txt2Img, formRequest(t, "POST", "/txt2img", map[string]string{
		"txt":       "ab\nc",
		"font_size": "16",
		"dpi":       "72",
		"spacing":   "2",
		"out_type":  "png",
	}))
	img, format := decodeOutImage(t, rr.Body.Bytes())
	if format != "png" {
		t.Fatalf("格式 = %q, want png", format)
	}
	// max=2 -> 2*16+20=52 宽; 2 行 -> 2*16*2+20=84 高
	if img.Bounds().Dx() != 52 || img.Bounds().Dy() != 84 {
		t.Fatalf("尺寸 = %dx%d, want 52x84", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

// ------------------------- 旋转/居中/拼接/裁剪 -------------------------

func TestImgRevolve(t *testing.T) {
	req := multipartRequest(t, "POST", "/img/revolve", map[string]string{"type": "180"}, map[string][][]byte{
		"file": {newPNG(100, 80, nil)},
	})
	rr := run(t, ImgRevolve, req)
	img, format := decodeOutImage(t, rr.Body.Bytes())
	if format != "png" {
		t.Fatalf("格式 = %q", format)
	}
	if img.Bounds().Dx() != 100 || img.Bounds().Dy() != 80 {
		t.Fatalf("尺寸 = %dx%d, want 100x80", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestImgRevolveMissingFile(t *testing.T) {
	rr := run(t, ImgRevolve, httptest.NewRequest("POST", "/img/revolve", nil))
	if b := decodeBody(t, rr); b.Code != 2001 {
		t.Fatalf("code = %d, want 2001", b.Code)
	}
}

func TestImgRevolveInvalidType(t *testing.T) {
	req := multipartRequest(t, "POST", "/img/revolve", map[string]string{"type": "45"}, map[string][][]byte{
		"file": {newPNG(10, 10, nil)},
	})
	rr := run(t, ImgRevolve, req)
	if b := decodeBody(t, rr); b.Code != 2001 {
		t.Fatalf("code = %d, want 2001", b.Code)
	}
}

func TestImgCenter(t *testing.T) {
	req := multipartRequest(t, "POST", "/img/center", nil, map[string][][]byte{
		"file": {newPNG(100, 80, nil)},
	})
	rr := run(t, ImgCenter, req)
	img, _ := decodeOutImage(t, rr.Body.Bytes())
	if img.Bounds().Dx() != 100 || img.Bounds().Dy() != 100 {
		t.Fatalf("尺寸 = %dx%d, want 100x100", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestImgInvert(t *testing.T) {
	req := multipartRequest(t, "POST", "/img/invert", nil, map[string][][]byte{
		"file": {newPNG(20, 20, color.RGBA{R: 255, G: 255, B: 255, A: 255})},
	})
	rr := run(t, ImgInvert, req)
	img, _ := decodeOutImage(t, rr.Body.Bytes())
	r, g, b, _ := img.At(0, 0).RGBA()
	if uint8(r>>8) != 0 || uint8(g>>8) != 0 || uint8(b>>8) != 0 {
		t.Fatalf("反色后像素 = (%d,%d,%d), want (0,0,0)", r>>8, g>>8, b>>8)
	}
}

func TestImgGray(t *testing.T) {
	req := multipartRequest(t, "POST", "/img/gray", nil, map[string][][]byte{
		"file": {newPNG(20, 20, color.RGBA{R: 255, A: 255})},
	})
	rr := run(t, ImgGray, req)
	img, _ := decodeOutImage(t, rr.Body.Bytes())
	r, g, b, _ := img.At(0, 0).RGBA()
	if uint8(r>>8) != uint8(g>>8) || uint8(g>>8) != uint8(b>>8) {
		t.Fatalf("灰度像素 = (%d,%d,%d)", r>>8, g>>8, b>>8)
	}
}

func TestImg2TxtHandler(t *testing.T) {
	req := multipartRequest(t, "POST", "/img2txt", nil, map[string][][]byte{
		"file": {newPNG(200, 200, nil)},
	})
	rr := run(t, Img2Txt, req)
	body := rr.Body.String()
	if body == "" {
		t.Fatal("字符画输出为空")
	}
	if !strings.Contains(body, "\n") {
		t.Fatalf("字符画应包含换行: %q", body[:minInt(len(body), 50)])
	}
	if ct := rr.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("Content-Type = %q", ct)
	}
}

func TestImgAlpha(t *testing.T) {
	req := multipartRequest(t, "POST", "/img/alpha", map[string]string{"percentage": "0.5"}, map[string][][]byte{
		"file": {newPNG(20, 20, color.RGBA{R: 255, A: 255})},
	})
	rr := run(t, ImgAlpha, req)
	img, _ := decodeOutImage(t, rr.Body.Bytes())
	_, _, _, a := img.At(0, 0).RGBA()
	if a == 0 || a == 65535 {
		t.Fatalf("alpha = %d, 期望半透明", a)
	}
}

func TestImgStitching(t *testing.T) {
	req := multipartRequest(t, "POST", "/img/stitching", map[string]string{"file_count": "2"}, map[string][][]byte{
		"file_1": {newPNG(100, 80, color.RGBA{R: 200, A: 255})},
		"file_2": {newPNG(60, 40, color.RGBA{B: 200, A: 255})},
	})
	rr := run(t, ImgStitching, req)
	img, _ := decodeOutImage(t, rr.Body.Bytes())
	if img.Bounds().Dx() != 100 || img.Bounds().Dy() != 120 {
		t.Fatalf("拼接尺寸 = %dx%d, want 100x120", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestImgStitchingTooFewFiles(t *testing.T) {
	rr := run(t, ImgStitching, formRequest(t, "POST", "/img/stitching", map[string]string{"file_count": "1"}))
	if b := decodeBody(t, rr); b.Code != 2001 {
		t.Fatalf("code = %d, want 2001", b.Code)
	}
}

func TestImgSudoku(t *testing.T) {
	files := map[string][][]byte{}
	for i := 1; i <= 4; i++ {
		files[fmt.Sprintf("file_%d", i)] = [][]byte{newPNG(100, 80, nil)}
	}
	req := multipartRequest(t, "POST", "/img/sudoku", map[string]string{"file_count": "4"}, files)
	rr := run(t, ImgSudoku, req)
	img, _ := decodeOutImage(t, rr.Body.Bytes())
	// 当前实现最后 resize 成单格尺寸
	if img.Bounds().Dx() != 100 || img.Bounds().Dy() != 80 {
		t.Fatalf("九宫格尺寸 = %dx%d, want 100x80", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestImgClipperRectangle(t *testing.T) {
	req := multipartRequest(t, "POST", "/img/clipper/rect", map[string]string{
		"x1": "10", "y1": "10", "x2": "50", "y2": "40",
	}, map[string][][]byte{"file": {newPNG(100, 80, nil)}})
	rr := run(t, ImgClipperRectangle, req)
	img, _ := decodeOutImage(t, rr.Body.Bytes())
	if img.Bounds().Dx() != 40 || img.Bounds().Dy() != 30 {
		t.Fatalf("裁剪尺寸 = %dx%d, want 40x30", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestImgClipperRectangleMissingFile(t *testing.T) {
	rr := run(t, ImgClipperRectangle, httptest.NewRequest("POST", "/img/clipper/rect", nil))
	if b := decodeBody(t, rr); b.Code != 2001 {
		t.Fatalf("code = %d, want 2001", b.Code)
	}
}

func TestImgClipperRound(t *testing.T) {
	req := multipartRequest(t, "POST", "/img/clipper/round", map[string]string{
		"x": "50", "y": "40", "r": "20",
	}, map[string][][]byte{"file": {newPNG(100, 80, nil)}})
	rr := run(t, ImgClipperRound, req)
	img, _ := decodeOutImage(t, rr.Body.Bytes())
	if img.Bounds().Dx() != 40 || img.Bounds().Dy() != 40 {
		t.Fatalf("圆形裁剪尺寸 = %dx%d, want 40x40", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

// ImgClipper 是未实现的接口: 只校验 number 奇偶, 不输出任何内容。
func TestImgClipperOddNumber(t *testing.T) {
	req := multipartRequest(t, "POST", "/img/clipper", map[string]string{"number": "3"}, map[string][][]byte{
		"file": {newPNG(20, 20, nil)},
	})
	rr := run(t, ImgClipper, req)
	if b := decodeBody(t, rr); b.Code != 2001 {
		t.Fatalf("code = %d, want 2001", b.Code)
	}
}

func TestImgClipperEvenNumberUnfinished(t *testing.T) {
	req := multipartRequest(t, "POST", "/img/clipper", map[string]string{"number": "2"}, map[string][][]byte{
		"file": {newPNG(20, 20, nil)},
	})
	rr := run(t, ImgClipper, req)
	if rr.Body.Len() != 0 {
		t.Fatalf("未实现的 ImgClipper 输出了 %d bytes", rr.Body.Len())
	}
	t.Log("注意(未实现): ImgClipper 偶数份裁剪 handler 直接返回, 不写任何响应内容")
}

// ------------------------- GIF -------------------------

func TestImg2Gif(t *testing.T) {
	req := multipartRequest(t, "POST", "/img2gif", nil, map[string][][]byte{
		"file": {
			newPNG(100, 80, color.RGBA{R: 255, A: 255}),
			newPNG(100, 80, color.RGBA{G: 255, A: 255}),
		},
	})
	rr := run(t, Img2Gif, req)
	if rr.Body.Len() == 0 {
		t.Fatal("Img2Gif 输出为空")
	}
	g, err := gif.DecodeAll(bytes.NewReader(rr.Body.Bytes()))
	if err != nil {
		t.Fatalf("gif 解码失败: %v", err)
	}
	if len(g.Image) != 2 {
		t.Fatalf("帧数 = %d, want 2", len(g.Image))
	}
}

func TestImg2GifNoFileFieldIsEmptyBody(t *testing.T) {
	// BUG 复现 (bug.md "gif生成报错 请求失败 : EOF"): multipart 中没有 file 字段时
	// r.MultipartForm.File["file"] 为 nil, CompositeGif 返回空数据且无 error,
	// handler 写出 200 空 body -> 客户端收到 EOF。
	req := multipartRequest(t, "POST", "/img2gif", map[string]string{"x": "1"}, nil)
	rr := run(t, Img2Gif, req)
	if rr.Body.Len() != 0 {
		t.Fatalf("无 file 字段时输出 = %d bytes, want 0", rr.Body.Len())
	}
	t.Log("BUG 复现: /img2gif 无 file 字段时返回 200 + 空 body (客户端 EOF)")
}

func TestImg2GifNonMultipartPanics(t *testing.T) {
	// BUG: r.ParseMultipartForm 的错误被忽略, 非 multipart 请求时 r.MultipartForm 为 nil,
	// 访问 r.MultipartForm.File 直接 panic。
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Logf("BUG 复现: Img2Gif 非 multipart 请求 panic: %v", r)
				return
			}
			t.Errorf("预期 Img2Gif 非 multipart 请求 panic, 但未发生")
		}()
		req := httptest.NewRequest("POST", "/img2gif", strings.NewReader("not multipart"))
		req.Header.Set("Content-Type", "text/plain")
		rr := httptest.NewRecorder()
		Img2Gif(rr, req)
	}()
}
