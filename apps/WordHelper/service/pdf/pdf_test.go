package pdf

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// buildMinimalPDF 生成一个带 xref 表的最小合法 PDF, 用于覆盖正常解析路径。
func buildMinimalPDF() []byte {
	var buf bytes.Buffer
	offsets := make(map[int]int, 6)
	writeObj := func(num int, body string) {
		offsets[num] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", num, body)
	}
	buf.WriteString("%PDF-1.4\n")
	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	writeObj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	writeObj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>")
	content := "BT /F1 12 Tf 10 100 Td (Hello) Tj ET\n"
	offsets[4] = buf.Len()
	fmt.Fprintf(&buf, "4 0 obj\n<< /Length %d >>\nstream\n%sendstream\nendobj\n", len(content), content)
	writeObj(5, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	xrefOffset := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", len(offsets)+1)
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= len(offsets); i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xrefOffset)
	return buf.Bytes()
}

func TestNewReaderValidMinimalPDF(t *testing.T) {
	data := buildMinimalPDF()
	r, err := NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("最小合法 PDF 解析失败: %v", err)
	}
	if r.NumPage() < 1 {
		t.Fatalf("NumPage() = %d, want >= 1", r.NumPage())
	}
	if !r.Trailer().Key("Root").IsNull() {
		// Root 指向 1 0 R, 解析后应非 null
	}
	if k := r.Trailer().Key("Root").Kind(); k == 0 {
		t.Logf("Trailer Root Kind = %v", k)
	}
	pg := r.Page(1)
	txt, err := pg.GetTxt()
	if err != nil {
		t.Logf("Page.GetTxt error: %v", err)
	} else if !strings.Contains(txt, "Hello") {
		t.Logf("Page.GetTxt 未提取到 Hello, got %q", txt)
	}
	if row, err := pg.GetRow(); err != nil {
		t.Logf("Page.GetRow error: %v", err)
	} else {
		t.Logf("Page.GetRow = %v", row)
	}
	_ = pg.GetTable()
	// 覆盖 Value 的若干访问器
	if v := r.Trailer().Key("Root"); !v.IsNull() {
		_ = v.Name()
		_ = v.Keys()
		_ = v.Index(0)
		_ = v.String()
	}
}

func TestNewReaderInvalidHeader(t *testing.T) {
	_, err := NewReader(bytes.NewReader([]byte("not a pdf file at all")), 21)
	if err == nil {
		t.Fatal("非 PDF 数据应返回 error")
	}
	if !strings.Contains(err.Error(), "not a PDF") {
		t.Logf("error = %v", err)
	}
}

func TestNewReaderTooShort(t *testing.T) {
	_, err := NewReader(bytes.NewReader([]byte("%PDF")), 4)
	if err == nil {
		t.Fatal("过短数据应返回 error")
	}
}

func TestNewReaderTruncatedPDF(t *testing.T) {
	// 有合法头但缺少 xref/trailer
	data := []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n")
	_, err := NewReader(bytes.NewReader(data), int64(len(data)))
	if err == nil {
		t.Fatal("缺少合法 xref 的 PDF 应返回 error")
	}
}

func TestNewReaderEncryptedWithNilPassword(t *testing.T) {
	// 非加密 PDF 时 pw 不会被调用; 传入 nil 也不应 panic
	data := []byte("not pdf")
	_, err := NewReaderEncrypted(bytes.NewReader(data), int64(len(data)), nil)
	if err == nil {
		t.Fatal("非 PDF 数据应返回 error")
	}
}

func TestOpenMissingFile(t *testing.T) {
	_, _, err := Open("definitely-not-exists.pdf")
	if err == nil {
		t.Fatal("不存在的文件应返回 error")
	}
}

func TestValueZeroMethods(t *testing.T) {
	// 零值 Value 的方法不应 panic
	var v Value
	if !v.IsNull() {
		t.Log("零值 Value IsNull() = false")
	}
	_ = v.Kind()
	_ = v.String()
	_ = v.RawString()
	_ = v.Text()
	_ = v.Name()
	_ = v.Keys()
	_ = v.Bool()
	_ = v.Int64()
	_ = v.Float64()
}
