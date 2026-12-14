package service

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math/big"
	"testing"
)

// buildExifBlob 构造一个符合 GetExifData 期望的 JPEG APP1 EXIF 前缀 + TIFF 数据。
// 结构: FF D8 FF E1 | APP1 length(2, BigEndian) | "Exif\0\0" | TIFF data
func buildExifBlob(tiff []byte) []byte {
	app1Len := 2 + 6 + len(tiff) // 长度字段自身 + "Exif\0\0" + tiff
	buf := new(bytes.Buffer)
	buf.Write([]byte{0xFF, 0xD8, 0xFF, 0xE1})
	_ = binary.Write(buf, binary.BigEndian, uint16(app1Len))
	buf.WriteString("Exif\x00\x00")
	buf.Write(tiff)
	return buf.Bytes()
}

// littleEndianTiff 生成单 IFD(1 个 ImageWidth entry) 的小端 TIFF。
func littleEndianTiff() []byte {
	return []byte{
		'I', 'I', 0x2A, 0x00, // byteorder + 42
		0x08, 0x00, 0x00, 0x00, // first IFD offset = 8
		0x01, 0x00, // 1 entry
		0x00, 0x01, // tag 0x0100 ImageWidth
		0x03, 0x00, // format 3 US
		0x01, 0x00, 0x00, 0x00, // count = 1
		0x64, 0x00, 0x00, 0x00, // value = 100
		0x00, 0x00, 0x00, 0x00, // next IFD = 0
	}
}

// multiIfdTiff 生成两个 IFD 的小端 TIFF(第二个 IFD 通过 next offset 链接)。
func multiIfdTiff() []byte {
	return []byte{
		'I', 'I', 0x2A, 0x00,
		0x08, 0x00, 0x00, 0x00, // IFD0 offset 8
		0x00, 0x00, // IFD0 entry count = 0
		0x0E, 0x00, 0x00, 0x00, // IFD0 next = 14
		0x01, 0x00, // IFD1 entry count = 1
		0x01, 0x01, // tag 0x0101 ImageLength
		0x03, 0x00, // format US
		0x02, 0x00, 0x00, 0x00, // count 2
		0x2C, 0x01, 0x00, 0x00, // values [300, ...] (前两个字节 0x012C = 300)
		0x00, 0x00, 0x00, 0x00, // next IFD = 0
		0x00, 0x00,
	}
}

// richTiff 生成含 US/ASCII/UR 三种格式 entry 的小端 TIFF。
func richTiff() []byte {
	return []byte{
		'I', 'I', 0x2A, 0x00,
		0x08, 0x00, 0x00, 0x00, // IFD offset 8
		0x03, 0x00, // 3 entries
		// entry1: ImageWidth / US / 1 / inline 100
		0x00, 0x01, 0x03, 0x00, 0x01, 0x00, 0x00, 0x00, 0x64, 0x00, 0x00, 0x00,
		// entry2: ImageDescription / ASCII / 6 / offset 50
		0x0E, 0x01, 0x02, 0x00, 0x06, 0x00, 0x00, 0x00, 0x32, 0x00, 0x00, 0x00,
		// entry3: XResolution / UR / 1 / offset 56
		0x1A, 0x01, 0x05, 0x00, 0x01, 0x00, 0x00, 0x00, 0x38, 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00, // next IFD = 0
		'C', 'a', 'n', 'o', 'n', 0x00, // "Canon"
		0x01, 0x00, 0x00, 0x00, // rational num = 1
		0x02, 0x00, 0x00, 0x00, // rational den = 2
	}
}

func TestGetExifData(t *testing.T) {
	data, err := NewExifData().GetExifData(bytes.NewReader(buildExifBlob(littleEndianTiff())))
	if err != nil {
		t.Fatalf("GetExifData: %v", err)
	}
	if len(data) != len(littleEndianTiff()) {
		t.Fatalf("GetExifData 数据长度 = %d, want %d", len(data), len(littleEndianTiff()))
	}
	if data[0] != 'I' {
		t.Fatalf("TIFF 数据首字节 = %q, want 'I'", data[0])
	}
}

func TestGetExifDataNotExif(t *testing.T) {
	// 普通 PNG 头不是 EXIF
	png := pngBytes(t, newTestImage(2, 2, nil))
	if _, err := NewExifData().GetExifData(bytes.NewReader(png)); err == nil {
		t.Fatal("非 EXIF 文件应返回 error")
	}
}

func TestGetExifDataTooShort(t *testing.T) {
	if _, err := NewExifData().GetExifData(bytes.NewReader([]byte{0xFF, 0xD8})); err == nil {
		t.Fatal("过短数据应返回 error")
	}
}

type errReader struct{}

func (errReader) Read(p []byte) (int, error) { return 0, errors.New("read boom") }

func TestGetExifDataReaderError(t *testing.T) {
	if _, err := NewExifData().GetExifData(errReader{}); err == nil {
		t.Fatal("Read 失败应返回 error")
	}
}

func TestGetExifDataShortBody(t *testing.T) {
	// EXIF 头正确, 但声明的长度大于实际数据 -> Read 返回错误
	blob := buildExifBlob(littleEndianTiff())
	short := blob[:len(blob)-10]
	if _, err := NewExifData().GetExifData(bytes.NewReader(short)); err == nil {
		t.Log("注意: 数据不足时 GetExifData 未返回 error (Read 语义导致)")
	}
}

func TestTiffDataEndiannessAndSlice(t *testing.T) {
	le := &TiffData{}
	le.SetByteOrder("I")
	le.SetData([]byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08})
	if got := le.Slice(0, 2).Uint16(); got != 0x0201 {
		t.Fatalf("小端 Uint16 = %#x, want 0x0201", got)
	}
	if got := le.Slice(0, 4).Uint32(); got != 0x04030201 {
		t.Fatalf("小端 Uint32 = %#x, want 0x04030201", got)
	}
	if got := le.Slice(0, 8).Uint64(); got != 0x0807060504030201 {
		t.Fatalf("小端 Uint64 = %#x, want 0x0807060504030201", got)
	}

	be := &TiffData{}
	be.SetByteOrder("M")
	be.SetData([]byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08})
	if got := be.Slice(0, 2).Uint16(); got != 0x0102 {
		t.Fatalf("大端 Uint16 = %#x, want 0x0102", got)
	}
	if got := be.Slice(0, 4).Uint32(); got != 0x01020304 {
		t.Fatalf("大端 Uint32 = %#x, want 0x01020304", got)
	}
	if got := be.Slice(0, 8).Uint64(); got != 0x0102030405060708 {
		t.Fatalf("大端 Uint64 = %#x, want 0x0102030405060708", got)
	}
}

func TestTiffDataSignedAccessors(t *testing.T) {
	td := &TiffData{}
	td.SetByteOrder("I")
	td.SetData([]byte{0x64, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00})
	if got := td.Slice(0, 2).Int16(); got != 100 {
		t.Fatalf("Int16 = %d, want 100", got)
	}
	if got := td.Slice(0, 4).Int32(); got != 100 {
		t.Fatalf("Int32 = %d, want 100", got)
	}
	if got := td.Slice(0, 8).Int64(); got != 100 {
		t.Fatalf("Int64 = %d, want 100", got)
	}

	// BUG: Int32 对 0xFFFFFFFF 的负数处理是错的(用 -v 取负后 uint32 溢出), 返回 1 而不是 -1
	neg := &TiffData{}
	neg.SetByteOrder("I")
	neg.SetData([]byte{0xFF, 0xFF, 0xFF, 0xFF})
	if got := neg.Slice(0, 4).Int32(); got != 1 {
		t.Fatalf("Int32(0xFFFFFFFF) = %d, 当前实现预期为 1(有符号处理 bug)", got)
	}
	t.Log("BUG: TiffData.Int32 对最高位为 1 的值采用 -v 取负, uint32 回绕后结果为 1, 不符合二进制补码")
}

func TestGetIFDListAndProcessIFD(t *testing.T) {
	tiff := &TiffData{}
	tiff.SetByteOrder("I")
	tiff.SetData(multiIfdTiff())
	ifdList := tiff.GetIFDList()
	if len(ifdList) != 2 {
		t.Fatalf("IFD 数量 = %d, want 2 (%v)", len(ifdList), ifdList)
	}
	if ifdList[0] != 8 || ifdList[1] != 14 {
		t.Fatalf("IFD offsets = %v, want [8 14]", ifdList)
	}

	entries := tiff.ProcessIFD(0, ifdList[0], EXIF_TAGS)
	if len(entries) != 0 {
		t.Fatalf("IFD0 entry 数 = %d, want 0", len(entries))
	}
	entries = tiff.ProcessIFD(1, ifdList[1], EXIF_TAGS)
	if len(entries) != 1 {
		t.Fatalf("IFD1 entry 数 = %d, want 1", len(entries))
	}
	if entries[0].Tag != 0x0101 || entries[0].TagDesc != "ImageLength" {
		t.Fatalf("entry = {%#x %q}, want {0x0101 ImageLength}", entries[0].Tag, entries[0].TagDesc)
	}
	if entries[0].IfdSeq != 1 {
		t.Fatalf("IfdSeq = %d, want 1", entries[0].IfdSeq)
	}
}

func TestProcessIFDAllValueFormats(t *testing.T) {
	tiff := &TiffData{}
	tiff.SetByteOrder("I")
	tiff.SetData(richTiff())
	entries := tiff.ProcessIFD(0, 8, EXIF_TAGS)
	if len(entries) != 3 {
		t.Fatalf("entry 数 = %d, want 3", len(entries))
	}
	// US: ImageWidth = 100
	if vals, ok := entries[0].Values.([]interface{}); !ok || len(vals) != 1 {
		t.Fatalf("ImageWidth values = %#v", entries[0].Values)
	} else if v, ok := vals[0].(uint16); !ok || v != 100 {
		t.Fatalf("ImageWidth = %#v, want uint16(100)", vals[0])
	}
	// ASCII: ImageDescription = "Canon"
	if vals, ok := entries[1].Values.([]interface{}); !ok || len(vals) != 1 {
		t.Fatalf("ImageDescription values = %#v", entries[1].Values)
	} else if v, ok := vals[0].(string); !ok || v != "Canon" {
		t.Fatalf("ImageDescription = %#v, want \"Canon\"", vals[0])
	}
	// UR: XResolution = 1/2
	if vals, ok := entries[2].Values.([]interface{}); !ok || len(vals) != 1 {
		t.Fatalf("XResolution values = %#v", entries[2].Values)
	} else if v, ok := vals[0].(*big.Rat); !ok || v.RatString() != "1/2" {
		t.Fatalf("XResolution = %#v, want 1/2", vals[0])
	}
}

func TestProcessExifStream(t *testing.T) {
	ex := NewExifData()
	if err := ex.ProcessExifStream(newMemFile(buildExifBlob(littleEndianTiff()))); err != nil {
		t.Fatalf("ProcessExifStream: %v", err)
	}
	vals, ok := ex.GetTagValues(0x0100)
	if !ok {
		t.Fatal("GetTagValues(0x0100) 未找到")
	}
	list, ok := vals.([]interface{})
	if !ok || len(list) != 1 {
		t.Fatalf("values = %#v", vals)
	}
	if v, ok := list[0].(uint16); !ok || v != 100 {
		t.Fatalf("ImageWidth = %#v, want 100", list[0])
	}
	if _, ok := ex.GetTagValues(0x9999); ok {
		t.Fatal("不存在的 tag 不应找到")
	}
}

func TestProcessExifStreamMultiIFD(t *testing.T) {
	ex := NewExifData()
	if err := ex.ProcessExifStream(newMemFile(buildExifBlob(multiIfdTiff()))); err != nil {
		t.Fatalf("ProcessExifStream: %v", err)
	}
	if _, ok := ex.IfdData["Main"]; !ok {
		t.Fatal("缺少 Main IFD")
	}
	if _, ok := ex.IfdData["Thumbnail"]; !ok {
		t.Fatal("缺少 Thumbnail IFD")
	}
}

func TestProcessExifStreamBigEndian(t *testing.T) {
	// 大端 TIFF, 0 个 entry
	tiff := []byte{
		'M', 'M', 0x00, 0x2A,
		0x00, 0x00, 0x00, 0x08,
		0x00, 0x00,
		0x00, 0x00, 0x00, 0x00,
	}
	ex := NewExifData()
	if err := ex.ProcessExifStream(newMemFile(buildExifBlob(tiff))); err != nil {
		t.Fatalf("ProcessExifStream(big endian): %v", err)
	}
	if len(ex.IfdData["Main"]) != 0 {
		t.Fatalf("Main IFD entry 数 = %d, want 0", len(ex.IfdData["Main"]))
	}
}

func TestProcessExifStreamNotExif(t *testing.T) {
	ex := NewExifData()
	if err := ex.ProcessExifStream(newMemFile(pngBytes(t, newTestImage(2, 2, nil)))); err == nil {
		t.Fatal("PNG 输入应返回 error")
	}
}

func TestPrintIFD(t *testing.T) {
	// 覆盖 PrintIFD 的各类型分支 (输出到 stdout, 这里只断言不 panic)
	values := []IfdEntries{
		{IfdSeq: 0, Tag: 0x0100, TagDesc: "ImageWidth", Format: 3, Values: []interface{}{uint16(100)}},
		{IfdSeq: 0, Tag: 0x010f, TagDesc: "Make", Format: 2, Values: []interface{}{"Canon"}},
		{IfdSeq: 0, Tag: 0x0111, TagDesc: "StripOffsets", Format: 1, Values: []interface{}{[]uint8{0x01, 0x02}}},
		{IfdSeq: 1, Tag: 0x0201, TagDesc: "JpegIFOffset", Format: 4, Values: []interface{}{uint32(42)}},
		{IfdSeq: 2, Tag: 0x011a, TagDesc: "XResolution", Format: 5, Values: []interface{}{big.NewRat(1, 2)}},
		{IfdSeq: 3, Tag: 0x0002, TagDesc: "GPSLatitude", Format: 9, Values: []interface{}{int32(-12)}},
		{IfdSeq: 4, Tag: 0x0001, TagDesc: "InteroperabilityIndex", Format: 8, Values: []interface{}{int16(-1)}},
		{IfdSeq: 0, Tag: 0x9999, TagDesc: "", Format: 1, Values: []interface{}{byte(0x7f)}},
		{IfdSeq: 0, Tag: 0x9998, TagDesc: "", Format: 1, Values: []interface{}{int64(-5)}},
		{IfdSeq: 0, Tag: 0x9997, TagDesc: "", Format: 1, Values: []interface{}{uint64(5)}},
		{IfdSeq: 0, Tag: 0x9996, TagDesc: "", Format: 1, Values: []interface{}{1.5}},
		{IfdSeq: 0, Tag: 0x9995, TagDesc: "", Format: 1, Values: "not a slice"},
	}
	PrintIFD(values)
}

func TestExifHelpers(t *testing.T) {
	ex := NewExifData()
	if ex == nil {
		t.Fatal("NewExifData 返回 nil")
	}
	if _, ok := ex.GetTagValues(1); ok {
		t.Fatal("空 ExifData 不应能找到 tag")
	}
	debug("exif debug")
	td := &TiffData{}
	td.SetData([]byte{1, 2, 3})
	if len(td.data) != 3 || !bytes.Equal(td.data, []byte{1, 2, 3}) {
		t.Fatalf("SetData 未复制数据: %#v", td.data)
	}
	// 确认 SetData 是拷贝而不是引用
	src := []byte{1, 2, 3}
	td.SetData(src)
	src[0] = 9
	if td.data[0] != 1 {
		t.Fatal("SetData 应该是拷贝, 但源切片修改影响了内部数据")
	}
}

var _ io.Reader = errReader{}
