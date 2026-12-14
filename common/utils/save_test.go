package utils

import (
	"bytes"
	"encoding/gob"
	"os"
	"path/filepath"
	"testing"
)

func TestGobEncodeAndDecode(t *testing.T) {
	data := "hello 世界, gob roundtrip"
	enc := GobEncodeStr(data)
	if len(enc) == 0 {
		t.Fatalf("GobEncodeStr returned empty bytes")
	}
	if got := GobDecoder(enc); got != data {
		t.Fatalf("GobDecoder(GobEncodeStr(x)) = %q, want %q", got, data)
	}

	// 空串也能正常往返
	if got := GobDecoder(GobEncodeStr("")); got != "" {
		t.Fatalf("empty string roundtrip = %q", got)
	}

	// 非法数据: 记录错误并返回空串
	if got := GobDecoder([]byte{0xff, 0xfe, 0xfd}); got != "" {
		t.Fatalf("GobDecoder(invalid) = %q, want empty", got)
	}
	if got := GobDecoder(nil); got != "" {
		t.Fatalf("GobDecoder(nil) = %q, want empty", got)
	}
}

func TestCompressedAndDecompress(t *testing.T) {
	cases := []string{"", "abc", "压缩与解压中文测试", string(bytes.Repeat([]byte("x"), 4096))}
	for _, c := range cases {
		compressed := Compressed(c)
		if len(compressed) == 0 {
			t.Errorf("Compressed(%q) returned empty bytes", c)
		}
		if got := Decompress(compressed); got != c {
			t.Errorf("Decompress(Compressed(%q)) = %q", c, got)
		}
	}

	// 非法数据
	if got := Decompress(nil); got != "" {
		t.Errorf("Decompress(nil) = %q, want empty", got)
	}
	if got := Decompress([]byte("not-zlib-data")); got != "" {
		t.Errorf("Decompress(invalid) = %q, want empty", got)
	}
}

func TestCheckFileExist(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "exist.txt")
	if CheckFileExist(path) {
		t.Fatalf("CheckFileExist(%q) = true for non-existent file", path)
	}
	if err := os.WriteFile(path, []byte("data"), 0644); err != nil {
		t.Fatalf("WriteFile err = %v", err)
	}
	if !CheckFileExist(path) {
		t.Fatalf("CheckFileExist(%q) = false for existing file", path)
	}
	// 目录也算存在
	if !CheckFileExist(dir) {
		t.Fatalf("CheckFileExist(dir) = false, want true")
	}
}

func TestFileWriteAndRead(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file.txt")

	FileWrite(path, []byte("first content"))
	if !CheckFileExist(path) {
		t.Fatalf("FileWrite did not create file")
	}
	got, err := FileRead(path)
	if err != nil {
		t.Fatalf("FileRead err = %v", err)
	}
	if string(got) != "first content" {
		t.Fatalf("FileRead = %q, want %q", string(got), "first content")
	}

	// 覆盖已有文件(实现会先删除再创建)
	FileWrite(path, []byte("second content 中文"))
	got, err = FileRead(path)
	if err != nil {
		t.Fatalf("FileRead err = %v", err)
	}
	if string(got) != "second content 中文" {
		t.Fatalf("FileWrite overwrite failed, FileRead = %q", string(got))
	}

	// 不存在的文件
	if _, err := FileRead(filepath.Join(dir, "nope.txt")); err == nil {
		t.Fatalf("FileRead(non-existent) expected error, got nil")
	}
}

func TestFileWriteToMissingDir(t *testing.T) {
	// 目录不存在时不会 panic, 仅记录日志
	dir := t.TempDir()
	FileWrite(filepath.Join(dir, "missing-sub", "file.txt"), []byte("x"))
	if CheckFileExist(filepath.Join(dir, "missing-sub", "file.txt")) {
		t.Fatalf("file should not exist in missing dir")
	}
}

type gobDemo struct {
	A int
	B string
}

func TestGobEncodeStrStructCompat(t *testing.T) {
	// 说明 GobEncodeStr 只接受 string, 结构体编码后无法用 GobDecoder 反序列化为 string
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(gobDemo{A: 1, B: "b"}); err != nil {
		t.Fatalf("encode err = %v", err)
	}
	if got := GobDecoder(buf.Bytes()); got != "" {
		t.Fatalf("GobDecoder(struct bytes) = %q, want empty (类型不匹配)", got)
	}
}
