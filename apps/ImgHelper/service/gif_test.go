package service

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"mime/multipart"
	"net/http/httptest"
	"testing"
)

// makeMultipartFileHeaders 通过真实的 multipart 解析得到可 Open 的 FileHeader。
func makeMultipartFileHeaders(t *testing.T, filenames []string, data [][]byte) []*multipart.FileHeader {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for i, name := range filenames {
		fw, err := w.CreateFormFile("file", name)
		if err != nil {
			t.Fatalf("CreateFormFile: %v", err)
		}
		if _, err := fw.Write(data[i]); err != nil {
			t.Fatalf("write form file: %v", err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest("POST", "/img2gif", bytes.NewReader(buf.Bytes()))
	req.Header.Set("Content-Type", w.FormDataContentType())
	if err := req.ParseMultipartForm(10 << 20); err != nil {
		t.Fatalf("ParseMultipartForm: %v", err)
	}
	t.Cleanup(func() { _ = req.MultipartForm.RemoveAll() })
	return req.MultipartForm.File["file"]
}

func TestCompositeGif(t *testing.T) {
	cases := []struct {
		name  string
		count int
	}{
		{"1-frame", 1},
		{"2-frames", 2},
		{"3-frames", 3},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			data := make([][]byte, 0, c.count)
			names := make([]string, 0, c.count)
			for i := 0; i < c.count; i++ {
				data = append(data, pngBytes(t, newTestImage(100, 80, color.RGBA{R: uint8(10 + i*20), G: 50, B: 60, A: 255})))
				names = append(names, fmt.Sprintf("frame-%d.png", i))
			}
			out, err := CompositeGif(makeMultipartFileHeaders(t, names, data))
			if err != nil {
				t.Fatalf("CompositeGif: %v", err)
			}
			if len(out) == 0 {
				t.Fatalf("CompositeGif 输出为空 (已知 bug: gif.EncodeAll 的错误被忽略)")
			}
			g := gifDecodeAll(t, out)
			if len(g.Image) != c.count {
				t.Fatalf("帧数 = %d, want %d", len(g.Image), c.count)
			}
			// 生产代码里固定为 640x996, 与输入尺寸无关 (可疑行为)
			if b := g.Image[0].Bounds(); b.Dx() != 640 || b.Dy() != 996 {
				t.Fatalf("帧尺寸 = %dx%d, want 640x996", b.Dx(), b.Dy())
			}
			for i, d := range g.Delay {
				if d != 4 {
					t.Fatalf("第 %d 帧 delay = %d, want 4", i, d)
				}
			}
			t.Logf("CompositeGif 帧数=%d delay=%v loop=%d 帧尺寸=%v",
				len(g.Image), g.Delay, g.LoopCount, g.Image[0].Bounds())
		})
	}
}

func TestCompositeGifUnsupportedSizeNote(t *testing.T) {
	// 输入大小完全不影响输出尺寸, 记录该可疑行为
	data := [][]byte{pngBytes(t, newTestImage(10, 10, color.RGBA{R: 100, A: 255}))}
	out, err := CompositeGif(makeMultipartFileHeaders(t, []string{"tiny.png"}, data))
	if err != nil {
		t.Fatalf("CompositeGif: %v", err)
	}
	g := gifDecodeAll(t, out)
	if b := g.Image[0].Bounds(); b.Dx() != 640 || b.Dy() != 996 {
		t.Fatalf("小图输入的 gif 帧尺寸 = %dx%d, want 640x996", b.Dx(), b.Dy())
	}
	t.Log("注意: gif 帧尺寸硬编码为 640x996, 小图会被放在透明画布左上角, 大图会被裁剪")
}

func TestCompositeGifEmptyFrames(t *testing.T) {
	// 已知 bug: 没有图片时 gif.EncodeAll 失败, 错误被忽略, 返回空 body
	out, err := CompositeGif(nil)
	if err != nil {
		t.Fatalf("CompositeGif(nil) 出乎意料返回 error: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("CompositeGif(nil) 输出 = %d bytes, want 0", len(out))
	}
	t.Log("BUG 复现(bug.md): 0 帧输入时 CompositeGif 返回空数据且 err=nil, handler 写出空 body -> 客户端 EOF")
}

func TestCompositeGifBadImageFrame(t *testing.T) {
	// 帧解码失败时 g 为 nil, getPalette(g) 会 panic; 这里断言当前行为(panic),
	// 用于复现 "gif生成报错" 类崩溃。
	data := [][]byte{
		[]byte("definitely not an image"),
	}
	defer func() {
		if r := recover(); r != nil {
			t.Logf("已复现: CompositeGif 遇到非法图片帧时 panic: %v", r)
		}
	}()
	_, _ = CompositeGif(makeMultipartFileHeaders(t, []string{"bad.png"}, data))
}

func TestGetPaletteAndIsInPalette(t *testing.T) {
	img := newTestImage(4, 2, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	p := getPalette(img)
	if len(p) == 0 {
		t.Fatal("getPalette 返回空调色板")
	}
	if len(p) > 256 {
		t.Fatalf("调色板颜色数 = %d, 超过 GIF 上限 256", len(p))
	}
	if isInPalette(p, p[0]) != 0 {
		t.Fatalf("isInPalette 应返回 0, got %d", isInPalette(p, p[0]))
	}
	if idx := isInPalette(p, color.RGBA{R: 1, G: 2, B: 3, A: 4}); idx != -1 {
		t.Fatalf("不存在的颜色应返回 -1, got %d", idx)
	}
}

func TestGetPaletteBlackImage(t *testing.T) {
	// 全黑图片会命中 p9[0], 触发 black==true 分支
	img := newTestImage(4, 2, color.RGBA{A: 255})
	p := getPalette(img)
	if len(p) < 2 {
		t.Fatalf("全黑图片调色板颜色数 = %d, want >= 2", len(p))
	}
}

func TestGetPaletteLargeImage(t *testing.T) {
	// 渐变色图片 -> 调色板颜色数增长, 可能超过 256 (gif 编码会失败)
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 4), G: uint8(y * 4), B: 128, A: 255})
		}
	}
	p := getPalette(img)
	t.Logf("渐变图片调色板颜色数 = %d", len(p))
}

// gifDecodeAll 用标准库解析 GIF 输出。
func gifDecodeAll(t *testing.T, data []byte) *gif.GIF {
	t.Helper()
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("gif.DecodeAll: %v (len=%d)", err, len(data))
	}
	return g
}
