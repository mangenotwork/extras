package utils

import (
	"regexp"
	"testing"
	"time"
)

func TestTimestamp2Time(t *testing.T) {
	ts := int64(1609459200) // 2021-01-01 00:00:00 UTC
	want := time.Unix(ts, 0).Format("2006-01-02 15:04:05")
	if got := Timestamp2Time(ts, "2006-01-02 15:04:05"); got != want {
		t.Errorf("Timestamp2Time(%d) = %q, want %q", ts, got, want)
	}

	now := time.Now().Unix()
	got := Timestamp2Time(now, "2006")
	if !regexp.MustCompile(`^\d{4}$`).MatchString(got) {
		t.Errorf("Timestamp2Time(now, 2006) = %q, want 4 digits", got)
	}

	// 支持自定义 layout
	got = Timestamp2Time(ts, "20060102")
	if got != time.Unix(ts, 0).Format("20060102") {
		t.Errorf("Timestamp2Time custom layout = %q", got)
	}
}

func TestStr2Timestamp(t *testing.T) {
	layouts := []string{
		"2006-01-02 15:04:05",
		"2006-01-02",
		"20060102 15:04:05",
		"20060102",
	}
	strs := []string{
		"2021-01-01 00:00:00",
		"2021-01-01",
		"20210101 00:00:00",
		"20210101",
	}
	for i, layout := range layouts {
		str := strs[i]
		ref, err := time.ParseInLocation(layout, str, time.Local)
		if err != nil {
			t.Fatalf("reference parse %q with %q err = %v", str, layout, err)
		}
		if got := Str2Timestamp(str); got != ref.Unix() {
			t.Errorf("Str2Timestamp(%q) = %d, want %d", str, got, ref.Unix())
		}
	}
}

func TestStr2TimestampInvalid(t *testing.T) {
	// 非法输入时返回零值 time.Time 的 Unix() (原实现只打印日志不返回错误)
	zero := time.Time{}.Unix()
	for _, in := range []string{"", "abc", "2021-13-01", "2021/01/01"} {
		if got := Str2Timestamp(in); got != zero {
			t.Errorf("Str2Timestamp(%q) = %d, want zero-value %d", in, got, zero)
		}
	}
}

func TestStr2TimestampStr(t *testing.T) {
	caseStr := "2021-01-01 00:00:00"
	want := Int642Str(Str2Timestamp(caseStr))
	if got := Str2TimestampStr(caseStr); got != want {
		t.Errorf("Str2TimestampStr(%q) = %q, want %q", caseStr, got, want)
	}
	if got := Str2TimestampStr("not-a-time"); got != Int642Str(time.Time{}.Unix()) {
		t.Errorf("Str2TimestampStr(invalid) = %q", got)
	}
}
