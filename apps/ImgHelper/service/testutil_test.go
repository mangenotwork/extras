package service

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"os"
	"testing"

	"github.com/mangenotwork/extras/common/conf"
	"golang.org/x/image/bmp"
)

// memFile 实现 multipart.File，用于在内存中构造"上传文件"，避免落盘。
type memFile struct{ *bytes.Reader }

func (memFile) Close() error { return nil }

func newMemFile(b []byte) multipart.File {
	return memFile{bytes.NewReader(b)}
}

// newTestImage 生成一张纯色 RGBA 图片。c 为 nil 时使用默认颜色。
func newTestImage(w, h int, c color.Color) *image.RGBA {
	if c == nil {
		c = color.RGBA{R: 200, G: 100, B: 50, A: 255}
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}

func pngBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	buf := new(bytes.Buffer)
	if err := png.Encode(buf, img); err != nil {
		t.Fatalf("png encode: %v", err)
	}
	return buf.Bytes()
}

func jpegBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	buf := new(bytes.Buffer)
	if err := jpeg.Encode(buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("jpeg encode: %v", err)
	}
	return buf.Bytes()
}

func gifBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	buf := new(bytes.Buffer)
	if err := gif.Encode(buf, img, &gif.Options{NumColors: 256}); err != nil {
		t.Fatalf("gif encode: %v", err)
	}
	return buf.Bytes()
}

func bmpBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	buf := new(bytes.Buffer)
	if err := bmp.Encode(buf, img); err != nil {
		t.Fatalf("bmp encode: %v", err)
	}
	return buf.Bytes()
}

func decodeImage(t *testing.T, data []byte) (image.Image, string) {
	t.Helper()
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode output image: %v (len=%d)", err, len(data))
	}
	return img, format
}

// TestMain：watermark.go 里的 fontTTFInit 依赖 os.Getwd()+conf.Arg.TTF，
// 因此把工作目录切到模块根目录（含 ttf/Alibaba-PuHuiTi-Heavy.ttf），并初始化字体。
func TestMain(m *testing.M) {
	if err := os.Chdir(".."); err != nil {
		fmt.Println("chdir to module root failed:", err)
		os.Exit(1)
	}
	conf.Arg.TTF = "/ttf/Alibaba-PuHuiTi-Heavy.ttf"
	FontTTFInit()
	if fontTTF == nil {
		fmt.Println("fontTTF 初始化失败, watermark 相关测试无法运行")
		os.Exit(1)
	}
	os.Exit(m.Run())
}
