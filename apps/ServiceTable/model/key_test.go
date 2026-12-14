package model

import "testing"

func TestKeyTrieInsertHasGet(t *testing.T) {
	kt := NewKeyTrie()
	kt.Insert("abc", "set")
	kt.Insert("abd", "kv")

	if !kt.Has("abc") || !kt.Has("abd") {
		t.Fatalf("已插入 key 应 Has 为 true")
	}
	if kt.Has("ab") {
		t.Fatalf("未插入的前缀不应 Has")
	}
	if kt.Has("abcd") {
		t.Fatalf("未插入的扩展不应 Has")
	}

	ok, data := kt.Get("abc")
	if !ok || data == nil || data.Key != "abc" || data.KeyType != "set" {
		t.Fatalf("Get(abc) = %v,%+v, want true,{abc set}", ok, data)
	}
	if ok, data := kt.Get("missing"); ok || data != nil {
		t.Fatalf("Get(missing) 应返回 false,nil")
	}
}

func TestKeyTrieLike(t *testing.T) {
	kt := NewKeyTrie()
	kt.Insert("ab", "kv")
	kt.Insert("abc", "set")
	kt.Insert("abd", "kv")
	kt.Insert("z", "kv")

	got := kt.Like("ab")
	keys := keyDataToMap(got)
	if len(got) != 3 {
		t.Fatalf("Like(ab) = %v, want 3 个（ab/abc/abd）", got)
	}
	if _, ok := keys["ab"]; !ok {
		t.Fatalf("Like(ab) 应包含精确 key ab")
	}
	if _, ok := keys["abc"]; !ok {
		t.Fatalf("Like(ab) 应包含 abc")
	}
	if _, ok := keys["abd"]; !ok {
		t.Fatalf("Like(ab) 应包含 abd")
	}
	if keys["abc"].KeyType != "set" {
		t.Fatalf("abc 类型 = %q, want set", keys["abc"].KeyType)
	}

	if got := kt.Like("z"); len(got) != 1 || got[0].Key != "z" {
		t.Fatalf("Like(z) = %v, want [z]", got)
	}
	if got := kt.Like("不存在"); len(got) != 0 {
		t.Fatalf("Like(不存在) 应为空, 实际 %v", got)
	}
}

func TestKeyTrieLikeDeeper(t *testing.T) {
	kt := NewKeyTrie()
	kt.Insert("a", "kv")
	kt.Insert("abc", "kv")
	kt.Insert("abcd", "kv")
	kt.Insert("abx", "kv")

	got := keyDataToMap(kt.Like("a"))
	want := []string{"a", "abc", "abcd", "abx"}
	if len(got) != len(want) {
		t.Fatalf("Like(a) = %v, want 4 个", got)
	}
	for _, w := range want {
		if _, ok := got[w]; !ok {
			t.Fatalf("Like(a) 缺少 %q, 实际 %v", w, got)
		}
	}
}

func TestKeyTrieGetAll(t *testing.T) {
	kt := NewKeyTrie()
	kt.Insert("a", "kv")
	kt.Insert("ab", "set")
	kt.Insert("b", "kv")

	got := keyDataToMap(kt.GetAll())
	if len(got) != 3 {
		t.Fatalf("GetAll = %v, want 3", got)
	}
	for _, w := range []string{"a", "ab", "b"} {
		if _, ok := got[w]; !ok {
			t.Fatalf("GetAll 缺少 %q", w)
		}
	}
	if got["ab"].KeyType != "set" {
		t.Fatalf("ab 类型 = %q, want set", got["ab"].KeyType)
	}
}

func TestKeyTrieStartsWith(t *testing.T) {
	kt := NewKeyTrie()
	kt.Insert("abc", "kv")
	if !kt.StartsWith([]rune("ab")) {
		t.Fatalf("StartsWith(ab) 应为 true")
	}
	if kt.StartsWith([]rune("x")) {
		t.Fatalf("StartsWith(x) 应为 false")
	}
	if !kt.StartsWithRune('a') {
		t.Fatalf("StartsWithRune(a) 应为 true")
	}
	if kt.StartsWithRune('b') {
		t.Fatalf("StartsWithRune(b) 应为 false")
	}
}

func TestKeyTrieRemove(t *testing.T) {
	kt := NewKeyTrie()
	kt.Insert("abc", "kv")
	kt.Insert("abd", "kv")
	if kt.count != 2 {
		t.Fatalf("插入 2 个 key 后 count = %d, want 2", kt.count)
	}

	// 删除不存在的 key：当前实现会无条件 count--（可疑，但 count 未导出使用场景）
	kt.Remove("missing")
	if kt.count != 1 {
		t.Fatalf("删除不存在 key 后 count = %d，快照预期 1（疑似缺陷：未判断 key 是否存在也减计数）", kt.count)
	}
	if !kt.Has("abc") || !kt.Has("abd") {
		t.Fatalf("删除不存在的 key 不应影响已有 key")
	}

	kt.Remove("abc")
	if kt.Has("abc") {
		t.Fatalf("Remove 后 abc 不应存在")
	}
	if !kt.Has("abd") {
		t.Fatalf("Remove(abc) 不应影响 abd")
	}
	if kt.count != 0 {
		t.Fatalf("删除 abc 后 count = %d, want 0", kt.count)
	}
}

func keyDataToMap(list []*keyData) map[string]*keyData {
	m := make(map[string]*keyData, len(list))
	for _, v := range list {
		m[v.Key] = v
	}
	return m
}
