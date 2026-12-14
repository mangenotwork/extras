package service

import (
	"strings"
	"testing"
	"time"
)

func TestGenerateDefault(t *testing.T) {
	seen := make(map[string]struct{}, 200)
	allowed := make(map[rune]struct{})
	for _, r := range DefaultABC {
		allowed[r] = struct{}{}
	}
	for i := 0; i < 200; i++ {
		id, err := Generate()
		if err != nil {
			t.Fatalf("Generate 返回错误: %v", err)
		}
		if len([]rune(id)) < 9 {
			t.Fatalf("短链码 %q 长度应 >= 9", id)
		}
		for _, r := range id {
			if _, ok := allowed[r]; !ok {
				t.Fatalf("短链码 %q 含非法字符 %q", id, r)
			}
		}
		if _, dup := seen[id]; dup {
			t.Fatalf("Generate 产生重复 id: %q", id)
		}
		seen[id] = struct{}{}
	}
}

func TestMustGenerate(t *testing.T) {
	id := MustGenerate()
	if len([]rune(id)) < 9 {
		t.Fatalf("MustGenerate 返回 %q，长度应 >= 9", id)
	}
}

func TestNewValidation(t *testing.T) {
	// worker 越界
	if _, err := New(32, DefaultABC, 1); err == nil {
		t.Fatalf("worker=32 应返回错误")
	}
	// 字母表长度错误
	if _, err := New(0, "abc", 1); err == nil {
		t.Fatalf("字母表长度错误应返回错误")
	}
	// 字母表有重复字符
	dup := DefaultABC[:63] + string(DefaultABC[0])
	if _, err := New(0, dup, 1); err == nil {
		t.Fatalf("字母表含重复字符应返回错误")
	}
	// 正常
	sid, err := New(31, DefaultABC, 1)
	if err != nil {
		t.Fatalf("New 正常参数不应报错: %v", err)
	}
	if sid.Worker() != 31 {
		t.Fatalf("Worker() = %d, want 31", sid.Worker())
	}
}

func TestMustNewPanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("MustNew 非法参数应 panic")
		}
	}()
	MustNew(32, DefaultABC, 1)
}

func TestShortidAccessors(t *testing.T) {
	sid := MustNew(7, DefaultABC, 42)
	if got := sid.Worker(); got != 7 {
		t.Fatalf("Worker() = %d, want 7", got)
	}
	wantEpoch := time.Date(2016, time.January, 1, 0, 0, 0, 0, time.UTC)
	if !sid.Epoch().Equal(wantEpoch) {
		t.Fatalf("Epoch() = %v, want %v", sid.Epoch(), wantEpoch)
	}
	abc := sid.Abc()
	if len(abc.Alphabet()) != len(DefaultABC) {
		t.Fatalf("字母表长度 = %d, want %d", len(abc.Alphabet()), len(DefaultABC))
	}
	if sid.String() == "" || !strings.Contains(sid.String(), "worker=7") {
		t.Fatalf("String() = %q，应包含 worker=7", sid.String())
	}
}

func TestEncodeRange(t *testing.T) {
	abc := MustNewAbc(DefaultABC, 1)
	if _, err := abc.Encode(1, 1, 3); err == nil {
		t.Fatalf("digits=3 应返回错误")
	}
	if _, err := abc.Encode(1, 1, 7); err == nil {
		t.Fatalf("digits=7 应返回错误")
	}
	// nsymbols 小于 computedSize 应报错：val 很大时需要更多位
	if _, err := abc.Encode(1<<40, 1, 4); err == nil {
		t.Fatalf("nsymbols 不足时应返回错误")
	}
	// nsymbols=0 自动计算长度
	res, err := abc.Encode(1, 0, 6)
	if err != nil {
		t.Fatalf("Encode(1,0,6) 报错: %v", err)
	}
	if len(res) == 0 {
		t.Fatalf("Encode(1,0,6) 返回空")
	}
	// 固定长度
	res, err = abc.Encode(12345, 4, 6)
	if err != nil {
		t.Fatalf("Encode 报错: %v", err)
	}
	if len(res) != 4 {
		t.Fatalf("Encode 长度 = %d, want 4", len(res))
	}
}

func TestMustEncodePanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("MustEncode 非法 digits 应 panic")
		}
	}()
	abc := MustNewAbc(DefaultABC, 1)
	abc.MustEncode(1, 1, 3)
}

func TestNewAbcDeterministic(t *testing.T) {
	a1 := MustNewAbc(DefaultABC, 7)
	a2 := MustNewAbc(DefaultABC, 7)
	if a1.Alphabet() != a2.Alphabet() {
		t.Fatalf("相同 seed 应生成相同字母表")
	}
	a3 := MustNewAbc(DefaultABC, 8)
	if a1.Alphabet() == a3.Alphabet() {
		t.Fatalf("不同 seed 生成的字母表不应相同")
	}
}

func TestAbcString(t *testing.T) {
	abc := MustNewAbc(DefaultABC, 1)
	s := abc.String()
	if !strings.Contains(s, "Abc{") || !strings.Contains(s, "alphabet=") {
		t.Fatalf("Abc.String() = %q", s)
	}
}

func TestNonUnique(t *testing.T) {
	if !nonUnique([]rune("aab")) {
		t.Fatalf("aab 应判定为有重复")
	}
	if nonUnique([]rune("abc")) {
		t.Fatalf("abc 不应判定为重复")
	}
}

func TestMaskedRandomInts(t *testing.T) {
	ints := maskedRandomInts(8, 0x3f-0x3)
	if len(ints) != 8 {
		t.Fatalf("长度 = %d, want 8", len(ints))
	}
	for _, v := range ints {
		if v < 0 || v > 0x3c {
			t.Fatalf("值 %d 超出 mask 范围", v)
		}
	}
	if ints2 := maskedRandomInts(0, 1); len(ints2) != 0 {
		t.Fatalf("size=0 应返回空切片")
	}
}

func TestGenerateInternalCounter(t *testing.T) {
	sid := MustNew(0, DefaultABC, 1)
	tm := time.Date(2020, time.January, 2, 3, 4, 5, 0, time.UTC)
	id1, err := sid.GenerateInternal(&tm, sid.Epoch())
	if err != nil {
		t.Fatalf("GenerateInternal 报错: %v", err)
	}
	id2, err := sid.GenerateInternal(&tm, sid.Epoch())
	if err != nil {
		t.Fatalf("GenerateInternal 报错: %v", err)
	}
	// 同一毫秒内第二次生成会扩展计数器，长度更长且互不相同
	if len([]rune(id1)) != 9 {
		t.Fatalf("首次 id 长度 = %d, want 9", len([]rune(id1)))
	}
	if len([]rune(id2)) <= 9 {
		t.Fatalf("同毫秒第二次 id 应扩展计数位，实际长度 %d", len([]rune(id2)))
	}
	if id1 == id2 {
		t.Fatalf("同一毫秒两次生成不应相同")
	}
}

func TestSetDefaultAndGetDefault(t *testing.T) {
	old := GetDefault()
	defer SetDefault(old)

	sid := MustNew(5, DefaultABC, 99)
	SetDefault(sid)
	if GetDefault() != sid {
		t.Fatalf("SetDefault 后 GetDefault 应返回新实例")
	}
	if got := GetDefault().Worker(); got != 5 {
		t.Fatalf("GetDefault().Worker() = %d, want 5", got)
	}
	// Generate 使用当前默认实例
	id := MustGenerate()
	if len([]rune(id)) < 9 {
		t.Fatalf("替换默认实例后 MustGenerate 返回 %q", id)
	}
}
