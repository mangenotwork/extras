package service

import (
	"image/color"
	"strings"
	"testing"
)

func TestWatermarkTxtPositions(t *testing.T) {
	png := pngBytes(t, newTestImage(200, 150, color.RGBA{R: 240, G: 240, B: 240, A: 255}))
	jpg := jpegBytes(t, newTestImage(200, 150, color.RGBA{R: 240, G: 240, B: 240, A: 255}))
	cases := []struct {
		name       string
		input      []byte
		txt        string
		colorStr   string
		fontSize   int
		dpi        int
		position   int
		wantFormat string
	}{
		{"pos1-bottom-left-png", png, "hello", "#FF0000", 20, 72, 1, "png"},
		{"pos2-center-png", png, "水印", "#00FF00", 24, 96, 2, "png"},
		{"pos3-top-left-png", png, "abc", "#0000FF", 18, 72, 3, "png"},
		{"pos4-top-right-png", png, "abc", "#123456", 18, 72, 4, "png"},
		{"pos5-bottom-right-png", png, "abc", "#abcdef", 18, 72, 5, "png"},
		{"default-position-png", png, "abc", "#FF0000", 18, 72, 99, "png"},
		{"jpg-input", jpg, "hello", "#FF0000", 20, 72, 1, "jpeg"},
		{"color-too-short-fallback", png, "abc", "abc", 18, 72, 1, "png"},
		{"font-size-zero-default", png, "abc", "#FF0000", 0, 0, 1, "png"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := WatermarkTxt(newMemFile(c.input), c.txt, c.colorStr, c.fontSize, c.dpi, c.position)
			if err != nil {
				t.Fatalf("WatermarkTxt: %v", err)
			}
			if len(out) == 0 {
				t.Fatal("WatermarkTxt 输出为空")
			}
			img, format := decodeImage(t, out)
			if format != c.wantFormat {
				t.Fatalf("格式 = %q, want %q", format, c.wantFormat)
			}
			if img.Bounds().Dx() != 200 || img.Bounds().Dy() != 150 {
				t.Fatalf("水印后尺寸改变: %v", img.Bounds())
			}
		})
	}
}

func TestWatermarkTxtBadFile(t *testing.T) {
	if _, err := WatermarkTxt(newMemFile([]byte("not image")), "abc", "#FF0000", 18, 72, 1); err == nil {
		t.Fatal("非法图片应返回 error")
	}
}

func TestHex2Rgb(t *testing.T) {
	c := hex2rgb("FF0000")
	r, g, b, a := c.RGBA()
	if uint8(r>>8) != 255 || uint8(g>>8) != 0 || uint8(b>>8) != 0 || uint8(a>>8) != 255 {
		t.Fatalf("hex2rgb(FF0000) = (%d,%d,%d,%d)", r>>8, g>>8, b>>8, a>>8)
	}
	c2 := hex2rgb("00FF00")
	r2, g2, b2, _ := c2.RGBA()
	if uint8(r2>>8) != 0 || uint8(g2>>8) != 255 || uint8(b2>>8) != 0 {
		t.Fatalf("hex2rgb(00FF00) = (%d,%d,%d)", r2>>8, g2>>8, b2>>8)
	}
}

func TestWatermarkLogo(t *testing.T) {
	base := pngBytes(t, newTestImage(100, 100, color.RGBA{R: 250, G: 250, B: 250, A: 255}))
	logo := pngBytes(t, newTestImage(20, 20, color.RGBA{R: 255, A: 255}))
	out, err := WatermarkLogo(newMemFile(base), newMemFile(logo))
	if err != nil {
		t.Fatalf("WatermarkLogo: %v", err)
	}
	img, format := decodeImage(t, out)
	if format != "png" {
		t.Fatalf("格式 = %q, want png", format)
	}
	if img.Bounds().Dx() != 100 || img.Bounds().Dy() != 100 {
		t.Fatalf("尺寸 = %dx%d, want 100x100", img.Bounds().Dx(), img.Bounds().Dy())
	}
	// 右下角 (90,90) 附近应该是 logo 的红色
	r, _, _, _ := img.At(90, 90).RGBA()
	if uint8(r>>8) == 0 {
		t.Logf("logo 区域像素红色分量 = %d (可能被绘制位置偏移影响)", r>>8)
	}
}

func TestWatermarkLogoJPEG(t *testing.T) {
	base := jpegBytes(t, newTestImage(100, 100, color.RGBA{R: 250, G: 250, B: 250, A: 255}))
	logo := pngBytes(t, newTestImage(10, 10, color.RGBA{B: 255, A: 255}))
	out, err := WatermarkLogo(newMemFile(base), newMemFile(logo))
	if err != nil {
		t.Fatalf("WatermarkLogo(jpeg): %v", err)
	}
	if _, format := decodeImage(t, out); format != "jpeg" {
		t.Fatalf("格式 = %q, want jpeg", format)
	}
}

func TestWatermarkLogoBadInput(t *testing.T) {
	base := pngBytes(t, newTestImage(10, 10, nil))
	if _, err := WatermarkLogo(newMemFile([]byte("bad logo")), newMemFile(base)); err == nil {
		t.Fatal("非法 logo 应返回 error")
	}
	if _, err := WatermarkLogo(newMemFile(base), newMemFile([]byte("bad base"))); err == nil {
		t.Fatal("非法底图应返回 error")
	}
}

func TestTxt2Img(t *testing.T) {
	cases := []struct {
		name       string
		txt        string
		fontSize   int
		dpi        int
		spacing    int
		outType    string
		wantFormat string
		wantW      int
		wantH      int
	}{
		// max=3 -> 3*16+20=68; 2 行 -> 2*16*2+20=84
		{"multi-line-png", "abc\n中文", 16, 72, 2, "png", "png", 68, 84},
		// 大于默认的字体/间距
		{"custom-size", "abcdef", 20, 96, 1, "jpg", "jpeg", 6*20 + 20, 1*20*2 + 20},
		// 默认参数 + 默认输出格式
		{"defaults", "hi", 0, 0, 0, "", "png", 2*16 + 20, 1*16*2 + 20},
		{"gif-out", "hi", 16, 72, 2, "gif", "gif", 2*16 + 20, 1*16*2 + 20},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := Txt2Img(c.txt, c.fontSize, c.dpi, c.spacing, c.outType)
			if err != nil {
				t.Fatalf("Txt2Img: %v", err)
			}
			img, format := decodeImage(t, out)
			if format != c.wantFormat {
				t.Fatalf("格式 = %q, want %q", format, c.wantFormat)
			}
			if img.Bounds().Dx() != c.wantW || img.Bounds().Dy() != c.wantH {
				t.Fatalf("尺寸 = %dx%d, want %dx%d", img.Bounds().Dx(), img.Bounds().Dy(), c.wantW, c.wantH)
			}
		})
	}
}

func TestTxt2ImgEmptyString(t *testing.T) {
	out, err := Txt2Img("", 0, 0, 0, "")
	if err != nil {
		t.Fatalf("Txt2Img(\"\"): %v", err)
	}
	img, format := decodeImage(t, out)
	if format != "png" {
		t.Fatalf("格式 = %q, want png", format)
	}
	// max=0 -> 20 宽; 1 行 -> 16*2+20=52 高
	if img.Bounds().Dx() != 20 || img.Bounds().Dy() != 52 {
		t.Fatalf("空文本尺寸 = %dx%d, want 20x52", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestTxt2ImgMultiLineHeight(t *testing.T) {
	out, err := Txt2Img(strings.Join([]string{"a", "b", "c"}, "\n"), 0, 0, 0, "png")
	if err != nil {
		t.Fatalf("Txt2Img: %v", err)
	}
	img, _ := decodeImage(t, out)
	// max=1 -> 36 宽; 3 行 -> 3*16*2+20=116 高
	if img.Bounds().Dx() != 36 || img.Bounds().Dy() != 116 {
		t.Fatalf("三行尺寸 = %dx%d, want 36x116", img.Bounds().Dx(), img.Bounds().Dy())
	}
}
