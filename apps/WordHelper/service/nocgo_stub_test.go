//go:build !cgo

package service

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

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

func TestGetOCRVersionStub(t *testing.T) {
	if got := GetOCRVersion(); got != "cgo disabled" {
		t.Fatalf("GetOCRVersion() = %q, want \"cgo disabled\"", got)
	}
}

func TestGetOCRLanguagesStub(t *testing.T) {
	langs, err := GetOCRLanguages()
	if err == nil {
		t.Fatal("!cgo 构建下 GetOCRLanguages 应返回 error")
	}
	if langs != nil {
		t.Fatalf("!cgo 构建下 languages 应为 nil, got %v", langs)
	}
	if !strings.Contains(err.Error(), "cgo") {
		t.Fatalf("error 信息应说明 cgo 未启用: %v", err)
	}
}

func TestOCRStub(t *testing.T) {
	out, err := OCR([]byte("fake image"), "chi_sim")
	if err == nil {
		t.Fatal("!cgo 构建下 OCR 应返回 error")
	}
	if out != "" {
		t.Fatalf("!cgo 构建下 OCR 输出应为空, got %q", out)
	}
	if !strings.Contains(err.Error(), "cgo") {
		t.Fatalf("error 信息应说明 cgo 未启用: %v", err)
	}
}

func TestHuihuaStub(t *testing.T) {
	// !cgo 构建下 Huihua 是桩, 恒返回 nil
	if got := Huihua(nil); got != nil {
		t.Fatalf("Huihua(nil) = %v, want nil", got)
	}
	if got := Huihua(makePNG(4, 4)); got != nil {
		t.Fatalf("Huihua(valid png) = %v, want nil (!cgo 桩)", got)
	}
}

func TestJieBaStub(t *testing.T) {
	for _, jieBaType := range []int{-1, 0, 1, 2, 3, 4, 5, 6, 7, 99} {
		got := JieBa("我是测试文本", jieBaType)
		if len(got) == 0 {
			t.Fatalf("!cgo 构建下 JieBa(type=%d) 返回空", jieBaType)
		}
		if _, ok := got[0].(string); !ok {
			t.Fatalf("JieBa(type=%d) 元素类型 = %T, want string", jieBaType, got[0])
		}
		if !strings.Contains(got[0].(string), "cgo") {
			t.Fatalf("JieBa(type=%d) 应返回 cgo 提示, got %q", jieBaType, got[0])
		}
	}
}

func TestJieBaStubEmptyString(t *testing.T) {
	got := JieBa("", 2)
	if len(got) == 0 {
		t.Fatal("JieBa(\"\") 返回空")
	}
}
