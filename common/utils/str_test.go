package utils

import (
	"strings"
	"testing"
)

func TestStr2Int(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"123", 123},
		{"-45", -45},
		{"0", 0},
		{"", 0},
		{"abc", 0},
		{"1.5", 0},
		{" 1", 0},
		{"0012", 12},
	}
	for _, c := range cases {
		if got := Str2Int(c.in); got != c.want {
			t.Errorf("Str2Int(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestStr2Int32(t *testing.T) {
	cases := []struct {
		in   string
		want int32
	}{
		{"123", 123},
		{"-7", -7},
		{"2147483647", 2147483647},
		{"-2147483648", -2147483648},
		// 溢出 int32 范围应返回 0
		{"2147483648", 0},
		{"abc", 0},
		{"", 0},
	}
	for _, c := range cases {
		if got := Str2Int32(c.in); got != c.want {
			t.Errorf("Str2Int32(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestStr2Int64(t *testing.T) {
	cases := []struct {
		in   string
		want int64
	}{
		{"123", 123},
		{"-9223372036854775808", -9223372036854775808},
		{"9223372036854775807", 9223372036854775807},
		// 溢出 int64 范围应返回 0
		{"9223372036854775808", 0},
		{"abc", 0},
		{"", 0},
	}
	for _, c := range cases {
		if got := Str2Int64(c.in); got != c.want {
			t.Errorf("Str2Int64(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestStr2Float64(t *testing.T) {
	cases := []struct {
		in   string
		want float64
	}{
		{"1.5", 1.5},
		{"-0.25", -0.25},
		{"1e3", 1000},
		{"0", 0},
		{"abc", 0},
		{"", 0},
	}
	for _, c := range cases {
		if got := Str2Float64(c.in); got != c.want {
			t.Errorf("Str2Float64(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

// TestStr2Bool 说明实现语义: 仅在黑名单中的值返回 false, 其它任意字符串(含空串)都返回 true
func TestStr2Bool(t *testing.T) {
	falseValues := []string{"0", "f", "F", "FALSE", "false", "False", "no", "否"}
	for _, v := range falseValues {
		if got := Str2Bool(v); got != false {
			t.Errorf("Str2Bool(%q) = %v, want false", v, got)
		}
	}

	trueValues := []string{"1", "t", "T", "TRUE", "true", "True", "yes", "是", "", "y", "on", "abc"}
	for _, v := range trueValues {
		if got := Str2Bool(v); got != true {
			t.Errorf("Str2Bool(%q) = %v, want true", v, got)
		}
	}
}

func TestInt642Str(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0"},
		{123, "123"},
		{-9, "-9"},
		{9223372036854775807, "9223372036854775807"},
	}
	for _, c := range cases {
		if got := Int642Str(c.in); got != c.want {
			t.Errorf("Int642Str(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}

type any2StringDemo struct {
	Name      string
	Age       int
	Tags      []string
	Sensitive string `sensitive:"true"`
	Ptr       *string
	hidden    string
}

func TestAny2StringScalar(t *testing.T) {
	if got := Any2String(nil); got != "" {
		t.Errorf("Any2String(nil) = %q, want empty", got)
	}
	if got := Any2String("abc"); got != "abc" {
		t.Errorf("Any2String(string) = %q, want %q", got, "abc")
	}
	if got := Any2String(123); got != "123" {
		t.Errorf("Any2String(123) = %q, want %q", got, "123")
	}
	if got := Any2String(true); got != "true" {
		t.Errorf("Any2String(true) = %q, want %q", got, "true")
	}
	if got := Any2String(1.5); got != "1.5" {
		t.Errorf("Any2String(1.5) = %q, want %q", got, "1.5")
	}
}

func TestAny2StringStruct(t *testing.T) {
	demo := &any2StringDemo{
		Name:      "Tom",
		Age:       20,
		Tags:      []string{"x", "y"},
		Sensitive: "secret-value",
		hidden:    "should-be-ignored",
	}
	got := Any2String(demo)

	if !strings.Contains(got, `Name: "Tom"`) {
		t.Errorf("Any2String struct missing Name, got: %s", got)
	}
	if !strings.Contains(got, "Age: 20") {
		t.Errorf("Any2String struct missing Age, got: %s", got)
	}
	if !strings.Contains(got, `Tags: ["x","y"]`) {
		t.Errorf("Any2String struct missing Tags, got: %s", got)
	}
	if !strings.Contains(got, "Sensitive: <sensitive>") {
		t.Errorf("Any2String struct missing sensitive mask, got: %s", got)
	}
	if strings.Contains(got, "should-be-ignored") {
		t.Errorf("Any2String struct should ignore unexported field, got: %s", got)
	}
	if strings.Contains(got, "Ptr") {
		t.Errorf("Any2String struct should ignore nil pointer field, got: %s", got)
	}
}

func TestAny2StringMapAndSlice(t *testing.T) {
	got := Any2String(map[string]string{"k": "v"})
	if !strings.Contains(got, `k: "v"`) {
		t.Errorf("Any2String map = %s, want contains k: \"v\"", got)
	}

	got = Any2String([]string{"a", "b"})
	if !strings.Contains(got, `"a"`) || !strings.Contains(got, `"b"`) {
		t.Errorf("Any2String slice = %s, want contains a and b", got)
	}
}

// 命名 string 类型会走 reflect.String 分支并执行 i.(string) 断言, 当前实现会 panic
func TestAny2StringNamedStringPanics(t *testing.T) {
	type myStr string
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("Any2String(myStr) expected panic, got none")
		}
	}()
	_ = Any2String(myStr("abc"))
}

func TestSliceDelNullString(t *testing.T) {
	cases := []struct {
		in   []string
		want []string
	}{
		{[]string{"a", "", "b", ""}, []string{"a", "b"}},
		{[]string{"", ""}, []string{}},
		{nil, []string{}},
		{[]string{"x"}, []string{"x"}},
	}
	for _, c := range cases {
		got := SliceDelNullString(c.in)
		if len(got) != len(c.want) {
			t.Errorf("SliceDelNullString(%v) len = %d, want %d", c.in, len(got), len(c.want))
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("SliceDelNullString(%v) = %v, want %v", c.in, got, c.want)
				break
			}
		}
	}
}

type copyDemo struct {
	A int
	B string
	C []string
}

func TestDeepCopy(t *testing.T) {
	src := &copyDemo{A: 1, B: "b", C: []string{"c1", "c2"}}
	dst := &copyDemo{}
	if err := DeepCopy(dst, src); err != nil {
		t.Fatalf("DeepCopy err = %v", err)
	}
	if dst.A != src.A || dst.B != src.B || len(dst.C) != len(src.C) || dst.C[0] != src.C[0] {
		t.Fatalf("DeepCopy result = %+v, want %+v", dst, src)
	}
	// 深 copy: 修改 dst 不应影响 src
	dst.C[0] = "changed"
	if src.C[0] != "c1" {
		t.Fatalf("DeepCopy is not deep: src.C[0] = %q", src.C[0])
	}
}

func TestDeepCopyError(t *testing.T) {
	dst := &copyDemo{}
	if err := DeepCopy(dst, nil); err == nil {
		t.Fatalf("DeepCopy(dst, nil) expected error, got nil")
	}
	if err := DeepCopy(dst, make(chan int)); err == nil {
		t.Fatalf("DeepCopy(dst, chan) expected error, got nil")
	}
}

func TestRandInt(t *testing.T) {
	if got := RandInt(5, 1); got != 5 {
		t.Errorf("RandInt(5,1) = %d, want 5", got)
	}
	for i := 0; i < 20; i++ {
		got := RandInt(5, 10)
		if got < 5 || got > 14 {
			t.Errorf("RandInt(5,10) = %d, want in [5,14]", got)
		}
	}
}

func TestRandIntZeroMaxPanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("RandInt(1,0) expected panic, got none")
		}
	}()
	_ = RandInt(1, 0)
}

func TestMD5(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", "d41d8cd98f00b204e9800998ecf8427e"},
		{"abc", "900150983cd24fb0d6963f7d28e17f72"},
	}
	for _, c := range cases {
		if got := MD5(c.in); got != c.want {
			t.Errorf("MD5(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	// 同一个串结果稳定, 且长度固定为 32
	if a, b := MD5("same"), MD5("same"); a != b || len(a) != 32 {
		t.Errorf("MD5 not stable or wrong length: %q %q (len=%d)", a, b, len(a))
	}
}

func TestP2ENoPanic(t *testing.T) {
	P2E()
}
