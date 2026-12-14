package service

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestImgCompressResize(t *testing.T) {
	img := newTestImage(100, 80, nil)
	cases := []struct {
		name       string
		width      int
		height     int
		outType    string
		wantFormat string
		wantW      int
		wantH      int
	}{
		{"png-scale-half", 50, 0, "png", "png", 50, 40},
		{"png-both", 40, 20, "png", "png", 40, 20},
		{"jpg", 50, 0, "jpg", "jpeg", 50, 40},
		{"jpeg", 50, 0, "jpeg", "jpeg", 50, 40},
		{"gif", 50, 0, "gif", "gif", 50, 40},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := ImgCompress(img, c.width, c.height, c.outType)
			if len(out) == 0 {
				t.Fatalf("ImgCompress 输出为空")
			}
			got, format := decodeImage(t, out)
			if format != c.wantFormat {
				t.Fatalf("格式 = %q, want %q", format, c.wantFormat)
			}
			b := got.Bounds()
			if b.Dx() != c.wantW || b.Dy() != c.wantH {
				t.Fatalf("尺寸 = %dx%d, want %dx%d", b.Dx(), b.Dy(), c.wantW, c.wantH)
			}
		})
	}
}

func TestImgCompressUnsupportedOutType(t *testing.T) {
	// ImgCompress 对不认识的 outType 不写入任何数据, 返回空 []byte 且不报错。
	out := ImgCompress(newTestImage(10, 10, nil), 5, 0, "bmp-unsupported")
	if len(out) != 0 {
		t.Fatalf("未知 outType 输出非空: %d", len(out))
	}
	t.Log("注意: ImgCompress 对未支持的 outType 返回空数据而非 error")
}

func TestRevolve(t *testing.T) {
	png := pngBytes(t, newTestImage(100, 80, nil))
	jpg := jpegBytes(t, newTestImage(100, 80, nil))
	cases := []struct {
		name    string
		revolve string
		input   []byte
		format  string
		wantW   int
		wantH   int
	}{
		{"90", "90", png, "png", 80, 100},
		{"180", "180", png, "png", 100, 80},
		{"270", "270", png, "png", 80, 100},
		{"empty-default-90", "", png, "png", 80, 100},
		{"90-jpeg", "90", jpg, "jpeg", 80, 100},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := Revolve(newMemFile(c.input), c.revolve)
			if err != nil {
				t.Fatalf("Revolve: %v", err)
			}
			got, format := decodeImage(t, out)
			if format != c.format {
				t.Fatalf("格式 = %q, want %q", format, c.format)
			}
			b := got.Bounds()
			if b.Dx() != c.wantW || b.Dy() != c.wantH {
				t.Fatalf("尺寸 = %dx%d, want %dx%d", b.Dx(), b.Dy(), c.wantW, c.wantH)
			}
		})
	}
}

func TestRevolveInvalidTypeAndBadFile(t *testing.T) {
	if _, err := Revolve(newMemFile(pngBytes(t, newTestImage(20, 10, nil))), "45"); err == nil {
		t.Fatal("非法旋转角度应返回 error")
	}
	if _, err := Revolve(newMemFile([]byte("not an image")), "90"); err == nil {
		t.Fatal("非图片输入应返回 error")
	}
}

func TestImgCenter(t *testing.T) {
	// 横图: 补成正方形
	png := pngBytes(t, newTestImage(100, 80, nil))
	out, err := ImgCenter(newMemFile(png))
	if err != nil {
		t.Fatalf("ImgCenter: %v", err)
	}
	got, _ := decodeImage(t, out)
	// 代码逻辑: max := Dx(), 输出 max*max
	if got.Bounds().Dx() != 100 || got.Bounds().Dy() != 100 {
		t.Fatalf("ImgCenter 尺寸 = %dx%d, want 100x100", got.Bounds().Dx(), got.Bounds().Dy())
	}
}

func TestImgCenterPortraitCrops(t *testing.T) {
	// 竖图: temp=(80-100)/2 = -10, 输出 80x80 并裁掉上下部分 —— 记录当前行为(非等比补白)
	out, err := ImgCenter(newMemFile(pngBytes(t, newTestImage(80, 100, nil))))
	if err != nil {
		t.Fatalf("ImgCenter(portrait): %v", err)
	}
	got, _ := decodeImage(t, out)
	if got.Bounds().Dx() != 80 || got.Bounds().Dy() != 80 {
		t.Fatalf("竖图 ImgCenter 尺寸 = %dx%d, want 80x80", got.Bounds().Dx(), got.Bounds().Dy())
	}
}

func TestImgCenterBadFile(t *testing.T) {
	if _, err := ImgCenter(newMemFile([]byte("bad"))); err == nil {
		t.Fatal("非法图片应返回 error")
	}
}

func TestImgInvert(t *testing.T) {
	png := pngBytes(t, newTestImage(20, 20, color.RGBA{R: 255, G: 255, B: 255, A: 255}))
	out, err := ImgInvert(newMemFile(png))
	if err != nil {
		t.Fatalf("ImgInvert: %v", err)
	}
	got, _ := decodeImage(t, out)
	r, g, b, _ := got.At(0, 0).RGBA()
	if uint8(r>>8) != 0 || uint8(g>>8) != 0 || uint8(b>>8) != 0 {
		t.Fatalf("白色反色后像素 = (%d,%d,%d), want (0,0,0)", r>>8, g>>8, b>>8)
	}
}

func TestImgGray(t *testing.T) {
	png := pngBytes(t, newTestImage(20, 20, color.RGBA{R: 255, G: 0, B: 0, A: 255}))
	out, err := ImgGray(newMemFile(png))
	if err != nil {
		t.Fatalf("ImgGray: %v", err)
	}
	got, _ := decodeImage(t, out)
	r, g, b, _ := got.At(0, 0).RGBA()
	if uint8(r>>8) != uint8(g>>8) || uint8(g>>8) != uint8(b>>8) {
		t.Fatalf("灰度化后像素不是灰色: (%d,%d,%d)", r>>8, g>>8, b>>8)
	}
}

func TestImg2TxtLargeImage(t *testing.T) {
	out, err := Img2Txt(newMemFile(pngBytes(t, newTestImage(200, 200, nil))))
	if err != nil {
		t.Fatalf("Img2Txt: %v", err)
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	// 代码里: width=80 height=50 (图像 >=150 时)
	if len(lines) != 50 {
		t.Fatalf("Img2Txt 行数 = %d, want 50", len(lines))
	}
	for i, line := range lines {
		if utf8.RuneCountInString(line) != 80 {
			t.Fatalf("第 %d 行字符数 = %d, want 80", i, utf8.RuneCountInString(line))
		}
	}
}

func TestImg2TxtSmallImage(t *testing.T) {
	out, err := Img2Txt(newMemFile(pngBytes(t, newTestImage(40, 30, nil))))
	if err != nil {
		t.Fatalf("Img2Txt: %v", err)
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(lines) != 30 {
		t.Fatalf("小图 Img2Txt 行数 = %d, want 30", len(lines))
	}
	if utf8.RuneCountInString(lines[0]) != 40 {
		t.Fatalf("小图第 1 行字符数 = %d, want 40", utf8.RuneCountInString(lines[0]))
	}
}

func TestImg2TxtBadFile(t *testing.T) {
	if _, err := Img2Txt(newMemFile([]byte("bad"))); err == nil {
		t.Fatal("非法图片应返回 error")
	}
}

func TestImgAlpha(t *testing.T) {
	png := pngBytes(t, newTestImage(20, 20, color.RGBA{R: 255, G: 0, B: 0, A: 255}))
	out, err := ImgAlpha(newMemFile(png), 0.5)
	if err != nil {
		t.Fatalf("ImgAlpha: %v", err)
	}
	got, format := decodeImage(t, out)
	if format != "png" {
		t.Fatalf("格式 = %q, want png", format)
	}
	if got.Bounds().Dx() != 20 || got.Bounds().Dy() != 20 {
		t.Fatalf("尺寸改变: %v", got.Bounds())
	}
	_, _, _, a := got.At(0, 0).RGBA()
	t.Logf("ImgAlpha(0.5) 后 alpha = %d (65535 为完全不透明)", a)
	if a == 0 || a == 65535 {
		t.Fatalf("ImgAlpha(0.5) alpha = %d, 期望介于 0 与 65535 之间", a)
	}
}

func TestImgAlphaFullAndOverflow(t *testing.T) {
	png := pngBytes(t, newTestImage(10, 10, color.RGBA{R: 10, G: 20, B: 30, A: 255}))
	// percentage = 1 保持 alpha
	out, err := ImgAlpha(newMemFile(png), 1.0)
	if err != nil {
		t.Fatalf("ImgAlpha(1.0): %v", err)
	}
	if len(out) == 0 {
		t.Fatal("ImgAlpha(1.0) 输出为空")
	}
	// percentage > 1 时 uint16 溢出会得到非预期 alpha, 仅断言不 panic 且可解码
	out2, err := ImgAlpha(newMemFile(png), 2.0)
	if err != nil {
		t.Fatalf("ImgAlpha(2.0): %v", err)
	}
	if _, format := decodeImage(t, out2); format != "png" {
		t.Fatalf("ImgAlpha(2.0) 格式 = %q", format)
	}
}

func TestImgStitching(t *testing.T) {
	files := []multipart.File{
		newMemFile(pngBytes(t, newTestImage(100, 80, color.RGBA{R: 200, A: 255}))),
		newMemFile(pngBytes(t, newTestImage(60, 40, color.RGBA{B: 200, A: 255}))),
	}
	out, err := ImgStitching(files)
	if err != nil {
		t.Fatalf("ImgStitching: %v", err)
	}
	got, format := decodeImage(t, out)
	if format != "png" {
		t.Fatalf("格式 = %q, want png", format)
	}
	// 最大宽度 100, 高度求和 80+40=120
	if got.Bounds().Dx() != 100 || got.Bounds().Dy() != 120 {
		t.Fatalf("拼接尺寸 = %dx%d, want 100x120", got.Bounds().Dx(), got.Bounds().Dy())
	}
}

func TestImgStitchingEmpty(t *testing.T) {
	// 空列表: 没有图片时不会报错, 返回空字节 (可疑行为)
	out, err := ImgStitching(nil)
	if err != nil {
		t.Fatalf("ImgStitching(nil): %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("空列表输出 = %d bytes, want 0", len(out))
	}
	t.Log("注意: ImgStitching(空列表) 返回空数据且 err=nil")
}

func TestImgStitchingBadFile(t *testing.T) {
	files := []multipart.File{
		newMemFile(pngBytes(t, newTestImage(10, 10, nil))),
		newMemFile([]byte("bad image")),
	}
	out, err := ImgStitching(files)
	if err == nil {
		t.Fatal("含非法图片时应返回 error")
	}
	if len(out) != 0 {
		t.Fatalf("出错时输出非空: %d", len(out))
	}
}

func TestImgStitchingSudoku(t *testing.T) {
	cases := []struct {
		name  string
		count int
	}{
		{"2-imgs", 2},
		{"4-imgs", 4},
		{"9-imgs", 9},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			files := make([]multipart.File, 0, c.count)
			for i := 0; i < c.count; i++ {
				files = append(files, newMemFile(pngBytes(t, newTestImage(100, 80, color.RGBA{R: uint8(i * 20), A: 255}))))
			}
			out, err := ImgStitchingSudoku(files)
			if err != nil {
				t.Fatalf("ImgStitchingSudoku: %v", err)
			}
			got, format := decodeImage(t, out)
			if format != "png" {
				t.Fatalf("格式 = %q, want png", format)
			}
			// 当前实现最后会 resize(width, height), 所以输出只有单个格子的尺寸
			if got.Bounds().Dx() != 100 || got.Bounds().Dy() != 80 {
				t.Fatalf("九宫格输出尺寸 = %dx%d, want 100x80 (当前实现会压缩成单格)",
					got.Bounds().Dx(), got.Bounds().Dy())
			}
		})
	}
}

func TestImgStitchingSudokuBadFile(t *testing.T) {
	files := []multipart.File{newMemFile([]byte("bad"))}
	if _, err := ImgStitchingSudoku(files); err == nil {
		t.Fatal("非法图片应返回 error")
	}
}

func TestClipperRectanglePNG(t *testing.T) {
	png := pngBytes(t, newTestImage(100, 80, color.RGBA{R: 10, G: 20, B: 30, A: 255}))
	out, err := ClipperRectangle(newMemFile(png), 10, 10, 50, 40)
	if err != nil {
		t.Fatalf("ClipperRectangle(png): %v", err)
	}
	got, format := decodeImage(t, out)
	if format != "png" {
		t.Fatalf("格式 = %q, want png", format)
	}
	if got.Bounds().Dx() != 40 || got.Bounds().Dy() != 30 {
		t.Fatalf("裁剪尺寸 = %dx%d, want 40x30", got.Bounds().Dx(), got.Bounds().Dy())
	}
}

func TestClipperRectangleJPEG(t *testing.T) {
	out, err := ClipperRectangle(newMemFile(jpegBytes(t, newTestImage(100, 80, nil))), 10, 10, 50, 40)
	if err != nil {
		t.Fatalf("ClipperRectangle(jpeg): %v", err)
	}
	got, format := decodeImage(t, out)
	if format != "jpeg" {
		t.Fatalf("格式 = %q, want jpeg", format)
	}
	if got.Bounds().Dx() != 40 || got.Bounds().Dy() != 30 {
		t.Fatalf("裁剪尺寸 = %dx%d, want 40x30", got.Bounds().Dx(), got.Bounds().Dy())
	}
}

func TestClipperRectangleGIF(t *testing.T) {
	out, err := ClipperRectangle(newMemFile(gifBytes(t, newTestImage(100, 80, nil))), 10, 10, 50, 40)
	if err != nil {
		t.Fatalf("ClipperRectangle(gif): %v", err)
	}
	if len(out) == 0 {
		t.Fatal("gif 裁剪输出为空")
	}
	if _, format := decodeImage(t, out); format != "gif" {
		t.Fatalf("格式 = %q, want gif", format)
	}
}

func TestClipperRectangleUnsupportedImageType(t *testing.T) {
	// 灰度 PNG 解码为 *image.Gray, 分支未处理: subImg 为 nil, png.Encode(nil) 直接 panic
	gray := image.NewGray(image.Rect(0, 0, 30, 30))
	for y := 0; y < 30; y++ {
		for x := 0; x < 30; x++ {
			gray.SetGray(x, y, color.Gray{Y: 128})
		}
	}
	buf := new(bytes.Buffer)
	if err := png.Encode(buf, gray); err != nil {
		t.Fatalf("encode gray png: %v", err)
	}
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Logf("BUG 复现: ClipperRectangle 对灰度 PNG panic: %v", r)
				return
			}
			t.Errorf("预期 ClipperRectangle 对灰度 PNG panic, 但未发生")
		}()
		_, _ = ClipperRectangle(newMemFile(buf.Bytes()), 5, 5, 20, 20)
	}()
}

func TestClipperRectangleInvalidType(t *testing.T) {
	if _, err := ClipperRectangle(newMemFile([]byte("bad")), 0, 0, 1, 1); err == nil {
		t.Fatal("非法图片应返回 error")
	}
}

func TestClipperRoundPNG(t *testing.T) {
	png := pngBytes(t, newTestImage(100, 80, color.RGBA{G: 200, A: 255}))
	out, err := ClipperRound(newMemFile(png), 50, 40, 20)
	if err != nil {
		t.Fatalf("ClipperRound(png): %v", err)
	}
	got, format := decodeImage(t, out)
	if format != "png" {
		t.Fatalf("格式 = %q, want png", format)
	}
	// circle.Bounds() = (x-r, y-r, x+r, y+r) = (30,20,70,60)
	if got.Bounds().Dx() != 40 || got.Bounds().Dy() != 40 {
		t.Fatalf("圆形裁剪尺寸 = %dx%d, want 40x40", got.Bounds().Dx(), got.Bounds().Dy())
	}
	t.Log("注意: ClipperRound 只用了 circle 的 Bounds() 做矩形裁剪, 并没有真正做圆形蒙版")
}

func TestClipperRoundOutOfBounds(t *testing.T) {
	// 半径过大时 Bounds 超出原图, SubImage 会自动裁剪, 仍应可解码
	png := pngBytes(t, newTestImage(100, 80, nil))
	out, err := ClipperRound(newMemFile(png), 10, 10, 50)
	if err != nil {
		t.Fatalf("ClipperRound(out of bounds): %v", err)
	}
	if len(out) == 0 {
		t.Fatal("越界圆形裁剪输出为空")
	}
	if _, format := decodeImage(t, out); format != "png" {
		t.Fatalf("格式 = %q", format)
	}
}

func TestClipperRoundBadFile(t *testing.T) {
	if _, err := ClipperRound(newMemFile([]byte("bad")), 1, 1, 1); err == nil {
		t.Fatal("非法图片应返回 error")
	}
}

func TestClipperRectangleJPEGTypeAssert(t *testing.T) {
	// jpeg 解码为 *image.YCbCr 才能走 jpeg 分支; 彩色 jpeg 满足该类型断言
	img, format := decodeImage(t, jpegBytes(t, newTestImage(30, 30, nil)))
	if format != "jpeg" {
		t.Fatalf("format = %q", format)
	}
	if _, ok := img.(*image.YCbCr); !ok {
		t.Logf("jpeg 解码类型 = %T (非 *image.YCbCr, 生产代码的类型断言会 panic)", img)
	}
}
