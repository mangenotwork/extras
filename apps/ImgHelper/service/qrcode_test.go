package service

import (
	"bytes"
	"image/png"
	"testing"
)

func TestQrCodeBase64(t *testing.T) {
	data, err := QrCodeBase64("https://github.com/mangenotwork/extras")
	if err != nil {
		t.Fatalf("QrCodeBase64: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("QrCodeBase64 返回空数据")
	}
	img, format := decodeImage(t, data)
	if format != "png" {
		t.Fatalf("QrCodeBase64 输出格式 = %q, want png", format)
	}
	if got, want := img.Bounds().Dx(), 256; got != want {
		t.Fatalf("QrCodeBase64 宽度 = %d, want %d", got, want)
	}
	if got, want := img.Bounds().Dy(), 256; got != want {
		t.Fatalf("QrCodeBase64 高度 = %d, want %d", got, want)
	}
}

func TestQrCodeBase64EmptyValue(t *testing.T) {
	// skip2/go-qrcode 对空内容返回 error "no data to encode"
	if _, err := QrCodeBase64(""); err == nil {
		t.Fatal("空内容应返回 error (no data to encode)")
	}
}

func TestBarcode(t *testing.T) {
	data, err := Barcode("123456789012")
	if err != nil {
		t.Fatalf("Barcode: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("Barcode 返回空数据")
	}
	img, format := decodeImage(t, data)
	if format != "png" {
		t.Fatalf("Barcode 输出格式 = %q, want png", format)
	}
	// barcode.Scale(cs, 350, 70)
	if got, want := img.Bounds().Dx(), 350; got != want {
		t.Fatalf("Barcode 宽度 = %d, want %d", got, want)
	}
	if got, want := img.Bounds().Dy(), 70; got != want {
		t.Fatalf("Barcode 高度 = %d, want %d", got, want)
	}
}

func TestBarcodeInvalidValuePanics(t *testing.T) {
	// BUG: code128.Encode 的 error 被忽略(cs, _ := ...), 非法内容时 cs=nil,
	// barcode.Scale(nil) 直接 panic, 而不是返回 error。
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Logf("BUG 复现: Barcode 非法内容 panic: %v", r)
				return
			}
			t.Errorf("预期 Barcode 非法内容 panic, 但未发生")
		}()
		_, _ = Barcode("中文字符-code128不支持")
	}()
}

func TestImageResize(t *testing.T) {
	img := newTestImage(100, 80, nil)
	out := ImageResize(img, 50, 50)
	if out == nil {
		t.Fatal("ImageResize 返回 nil")
	}
	b := out.Bounds()
	if b.Dx() != 50 || b.Dy() != 50 {
		t.Fatalf("ImageResize 尺寸 = %dx%d, want 50x50", b.Dx(), b.Dy())
	}
}

func TestImageResizeKeepRatioWithZero(t *testing.T) {
	// width 或 height 为 0 时 nfnt/resize 保持宽高比。
	img := newTestImage(100, 80, nil)
	out := ImageResize(img, 0, 40)
	if out == nil {
		t.Fatal("ImageResize 返回 nil")
	}
	b := out.Bounds()
	if b.Dy() != 40 {
		t.Fatalf("ImageResize 高度 = %d, want 40", b.Dy())
	}
	if b.Dx() != 50 {
		t.Fatalf("ImageResize 宽度 = %d, want 50 (保持 100:80 比例)", b.Dx())
	}
}

func TestCreateQrCode(t *testing.T) {
	img, err := createQrCode("hello")
	if err != nil {
		t.Fatalf("createQrCode: %v", err)
	}
	if img == nil {
		t.Fatal("createQrCode 返回 nil 图片")
	}
	if img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
		t.Fatalf("createQrCode 尺寸 = %dx%d, want 256x256", img.Bounds().Dx(), img.Bounds().Dy())
	}
	// 输出的图片可以被 PNG 编码
	buf := new(bytes.Buffer)
	if err := png.Encode(buf, img); err != nil {
		t.Fatalf("png.Encode(createQrCode): %v", err)
	}
	if buf.Len() == 0 {
		t.Fatal("createQrCode PNG 编码为空")
	}
}
