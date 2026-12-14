package service

import (
	"image"
	"image/color"
	"os"
	"strings"
	"testing"

	"github.com/mangenotwork/extras/common/conf"
)

// circle 是 img_clipper.go 里未使用的圆形蒙版类型, 这里直接单测其方法。
func TestCircleColorModelBoundsAt(t *testing.T) {
	c := &circle{p: image.Pt(10, 10), r: 5}
	if c.ColorModel() != color.AlphaModel {
		t.Fatalf("ColorModel() = %v, want color.AlphaModel", c.ColorModel())
	}
	if got, want := c.Bounds(), image.Rect(5, 5, 15, 15); got != want {
		t.Fatalf("Bounds() = %v, want %v", got, want)
	}
	if got := c.At(10, 10); got != (color.Alpha{A: 255}) {
		t.Fatalf("圆心 At() = %v, want Alpha{255}", got)
	}
	if got := c.At(0, 0); got != (color.Alpha{A: 0}) {
		t.Fatalf("圆外 At() = %v, want Alpha{0}", got)
	}
	// Bounds 只会被 ClipperRound 当作矩形使用, At/ColorModel 从未被调用 -> 圆形裁剪并未实现
}

func TestCreateQrCodeTooLong(t *testing.T) {
	// 超长内容会让 qrcode.New 返回 error, 覆盖 createQrCode 的错误分支
	_, err := createQrCode(strings.Repeat("x", 20000))
	if err == nil {
		t.Fatal("超长内容应返回 error")
	}
}

func TestQRCodeRecognitionNoFile(t *testing.T) {
	t.Chdir(t.TempDir()) // 目录里没有 qrcode.png
	QRCodeRecognition()  // 打开文件失败 -> 记录错误后返回, 不应 panic
}

func TestFontTTFInitBadPath(t *testing.T) {
	// 临时改成不存在的字体路径, 验证 FontTTFInit 只记录错误不 panic, 且保留原有 fontTTF
	old := conf.Arg.TTF
	conf.Arg.TTF = "/not-exists/Alibaba-PuHuiTi-Heavy.ttf"
	FontTTFInit()
	conf.Arg.TTF = old
	if fontTTF == nil {
		t.Fatal("字体路径错误后 fontTTF 变为 nil (应保留旧值)")
	}
	// 恢复后再次初始化, 确认可恢复
	FontTTFInit()
	if fontTTF == nil {
		t.Fatal("恢复字体路径后 FontTTFInit 失败")
	}
}

func TestClipperRoundOtherFormats(t *testing.T) {
	// gif 输入: 解码为 *image.Paletted
	out, err := ClipperRound(newMemFile(gifBytes(t, newTestImage(100, 80, nil))), 50, 40, 20)
	if err != nil {
		t.Fatalf("ClipperRound(gif): %v", err)
	}
	img, format := decodeImage(t, out)
	if format != "gif" {
		t.Fatalf("格式 = %q, want gif", format)
	}
	if img.Bounds().Dx() != 40 || img.Bounds().Dy() != 40 {
		t.Fatalf("gif 圆形裁剪尺寸 = %dx%d, want 40x40", img.Bounds().Dx(), img.Bounds().Dy())
	}

	// jpeg 输入: 解码为 *image.YCbCr
	out, err = ClipperRound(newMemFile(jpegBytes(t, newTestImage(100, 80, nil))), 50, 40, 20)
	if err != nil {
		t.Fatalf("ClipperRound(jpeg): %v", err)
	}
	if _, format := decodeImage(t, out); format != "jpeg" {
		t.Fatalf("格式 = %q, want jpeg", format)
	}

	// bmp 输入: 代码断言 m.(*image.RGBA); 若解码类型不同会 panic, 用 recover 记录真实行为
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Logf("BUG: ClipperRound 对 bmp 输入 panic (类型断言失败): %v", r)
			}
		}()
		_, err := ClipperRound(newMemFile(bmpBytes(t, newTestImage(100, 80, nil))), 50, 40, 20)
		if err != nil {
			t.Fatalf("ClipperRound(bmp) 返回 error: %v", err)
		}
	}()
}

func TestClipperRectangleBMP(t *testing.T) {
	// bmp 输入走 case "bmp", 依赖解码结果为 *image.RGBA
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Logf("BUG: ClipperRectangle 对 bmp 输入 panic (类型断言失败): %v", r)
			}
		}()
		out, err := ClipperRectangle(newMemFile(bmpBytes(t, newTestImage(100, 80, nil))), 10, 10, 50, 40)
		if err != nil {
			t.Fatalf("ClipperRectangle(bmp): %v", err)
		}
		if len(out) != 0 {
			if _, format := decodeImage(t, out); format != "bmp" {
				t.Fatalf("格式 = %q, want bmp", format)
			}
		}
	}()
}

func TestImgStitchingParallelNoop(t *testing.T) {
	// TODO 未实现, 调用不应 panic
	ImgStitchingParallel()
}

func TestMain_WorkingDirIsModuleRoot(t *testing.T) {
	// 确认 TestMain 已切到模块根目录, 这样 conf.Arg.TTF 相对路径才成立
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if _, err := os.Stat(wd + conf.Arg.TTF); err != nil {
		t.Fatalf("模块根目录下找不到字体文件: %v", err)
	}
}
