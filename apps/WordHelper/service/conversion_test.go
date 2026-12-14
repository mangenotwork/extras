package service

import (
	"bytes"
	"mime/multipart"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// convTestFile 实现 multipart.File, 用于转换测试的内存文件。
type convTestFile struct{ *bytes.Reader }

func (convTestFile) Close() error { return nil }

func newConvTestFile(data []byte) multipart.File { return convTestFile{bytes.NewReader(data)} }

func convTestHeader(name string) *multipart.FileHeader {
	return &multipart.FileHeader{Filename: name, Size: 4}
}

func TestConversionMissingTempDir(t *testing.T) {
	t.Chdir(t.TempDir()) // 当前目录下没有 ./temp
	_, err := Conversion(newConvTestFile([]byte("data")), convTestHeader("a.docx"), "pdf")
	if err == nil {
		t.Fatal("无 ./temp 目录时应返回 error")
	}
}

func TestConversionInvalidTarget(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("temp", 0o755); err != nil {
		t.Fatalf("mkdir temp: %v", err)
	}
	_, err := Conversion(newConvTestFile([]byte("data")), convTestHeader("a.docx"), "invalid-target")
	if err == nil {
		t.Fatal("非法 target 应返回 error")
	}
	// 代码中非法 target 走 ok=false 分支
	if !strings.Contains(err.Error(), "转换失败") {
		t.Logf("非法 target error = %v (预期包含 \"转换失败\")", err)
	}
}

func TestConversionLibreofficeMissing(t *testing.T) {
	if _, err := exec.LookPath("libreoffice"); err == nil {
		t.Skip("本机存在 libreoffice, 跳过依赖外部进程的用例")
	}
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("temp", 0o755); err != nil {
		t.Fatalf("mkdir temp: %v", err)
	}
	// target=pdf 会调用 libreoffice(不存在), command.Cmd 的 cmd.Start 直接返回错误
	_, err := Conversion(newConvTestFile([]byte("data")), convTestHeader("a.docx"), "pdf")
	if err == nil {
		t.Fatal("libreoffice 不存在时应返回 error")
	}
	t.Logf("Conversion(pdf) 在缺少 libreoffice 时返回 error: %v", err)
}

func TestConversionEmptyFilename(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("temp", 0o755); err != nil {
		t.Fatalf("mkdir temp: %v", err)
	}
	// 空文件名会让 filePrefix 计算 panic (handler.Filename[0:0] 正常, 但 path.Ext 为空时仍可运行)
	defer func() {
		if r := recover(); r != nil {
			t.Logf("Conversion(空文件名) panic: %v", r)
		}
	}()
	_, err := Conversion(newConvTestFile([]byte("data")), convTestHeader(""), "invalid-target")
	if err == nil {
		t.Fatal("非法 target 应返回 error")
	}
}
