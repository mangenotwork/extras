package service

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"
)

func newTestImage() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 100, 50))
	for x := 0; x < 100; x++ {
		for y := 0; y < 50; y++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 128, A: 255})
		}
	}
	return img
}

func TestImgCompressFormats(t *testing.T) {
	img := newTestImage()

	cases := []struct {
		outType string
		decode  func([]byte) (image.Image, error)
	}{
		{"png", func(b []byte) (image.Image, error) { return png.Decode(bytes.NewReader(b)) }},
		{"PNG", func(b []byte) (image.Image, error) { return png.Decode(bytes.NewReader(b)) }},
		{"jpg", func(b []byte) (image.Image, error) { return jpeg.Decode(bytes.NewReader(b)) }},
		{"jpeg", func(b []byte) (image.Image, error) { return jpeg.Decode(bytes.NewReader(b)) }},
		{"gif", func(b []byte) (image.Image, error) { return gif.Decode(bytes.NewReader(b)) }},
	}
	for _, c := range cases {
		t.Run(c.outType, func(t *testing.T) {
			out := ImgCompress(img, 40, 0, c.outType)
			if len(out) == 0 {
				t.Fatalf("ImgCompress(%q) 返回空数据", c.outType)
			}
			decoded, err := c.decode(out)
			if err != nil {
				t.Fatalf("压缩结果无法按 %q 解码: %v", c.outType, err)
			}
			b := decoded.Bounds()
			if b.Dx() != 40 {
				t.Fatalf("宽 = %d, want 40", b.Dx())
			}
			// height=0 表示按比例缩放：100x50 -> 40x20
			if b.Dy() != 20 {
				t.Fatalf("高 = %d, want 20", b.Dy())
			}
		})
	}
}

// 不支持的格式（大小写/类型不在 switch 里）返回空数据。
func TestImgCompressUnsupportedType(t *testing.T) {
	img := newTestImage()
	if out := ImgCompress(img, 10, 10, "bmp"); len(out) != 0 {
		t.Fatalf("不支持的 outType 应返回空数据, 实际 %d 字节", len(out))
	}
	if out := ImgCompress(img, 10, 10, ""); len(out) != 0 {
		t.Fatalf("空 outType 应返回空数据, 实际 %d 字节", len(out))
	}
}

// MakeBucket/BucketList/BucketFiles/UploadFile/GetFile 都依赖真实 MinIO 服务，本环境不可达，跳过。
func TestMinioNetworkServiceSkip(t *testing.T) {
	t.Skip("MinIO 服务不可达：MakeBucket/BucketList/BucketFiles/UploadFile/GetFile 依赖真实 minio 服务，跳过")
}
