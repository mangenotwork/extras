package model

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mangenotwork/extras/common/utils"
)

func TestTrieAddSearchRemove(t *testing.T) {
	tr := NewTrie()
	tr.Add("  坏词  ") // 前后空格会被 TrimSpace
	tr.Add("测试")

	if !tr.Search("坏词") {
		t.Fatalf("Add+TrimSpace 后应能搜到 坏词")
	}
	if !tr.Search("测试") {
		t.Fatalf("应能搜到 测试")
	}
	if tr.Search("坏") {
		t.Fatalf("未完整添加的前缀不应被 Search 认为命中")
	}
	if tr.Search("不存在") {
		t.Fatalf("不存在的词不应命中")
	}
	if tr.Search("") {
		t.Fatalf("空词不应命中")
	}

	// 删除一个词后另一个仍可搜到
	if err := tr.RemoveWord("测试"); err != nil {
		t.Fatalf("RemoveWord 返回错误: %v", err)
	}
	if tr.Search("测试") {
		t.Fatalf("删除后不应再搜到 测试")
	}
	if !tr.Search("坏词") {
		t.Fatalf("删除 测试 不应影响 坏词")
	}

	// 删除不存在的词不报错
	if err := tr.RemoveWord("不存在的词"); err != nil {
		t.Fatalf("RemoveWord 不存在的词不应报错: %v", err)
	}

	// 空 key 报错
	if err := tr.RemoveWord(""); err == nil {
		t.Fatalf("RemoveWord 空 key 应返回错误")
	}
}

func TestTrieRemoveSharedPrefix(t *testing.T) {
	tr := NewTrie()
	tr.Add("abc")
	tr.Add("abd")
	if !tr.Search("abc") || !tr.Search("abd") {
		t.Fatalf("前置条件失败")
	}
	if err := tr.RemoveWord("abc"); err != nil {
		t.Fatalf("RemoveWord 失败: %v", err)
	}
	if tr.Search("abc") {
		t.Fatalf("abc 应被删除")
	}
	if !tr.Search("abd") {
		t.Fatalf("abd 不应被删除")
	}
	// 再添加回来
	tr.Add("abc")
	if !tr.Search("abc") {
		t.Fatalf("重新添加后应能搜到")
	}
}

func TestTriePrefixSearch(t *testing.T) {
	tr := NewTrie()
	tr.Add("abc")
	tr.Add("abcd")
	tr.Add("abx")
	tr.Add("z")

	// 当前 collectNode 在遇到 end 节点时会 continue，不再收集其后代，
	// 因此 abcd(前缀 ab 下 abc 的后代) 不会被收集（疑似缺陷，见报告）。
	if got := len(tr.PrefixSearch("ab")); got != 2 {
		t.Fatalf("PrefixSearch(ab) 实际命中 %d 个词，快照预期 2（abc/abx；abcd 因 end 节点剪枝丢失）", got)
	}
	if got := len(tr.PrefixSearch("abc")); got != 1 {
		t.Fatalf("PrefixSearch(abc) 实际命中 %d 个词，快照预期 1（abcd 丢失）", got)
	}
	if got := len(tr.PrefixSearch("z")); got != 1 {
		t.Fatalf("PrefixSearch(z) 应命中 1 个词，实际 %d", got)
	}
	if got := len(tr.PrefixSearch("不存在的")); got != 0 {
		t.Fatalf("PrefixSearch 不存在前缀应返回 0，实际 %d", got)
	}
}

func TestTrieBlockWordNormal(t *testing.T) {
	tr := NewTrie()
	tr.Add("敏感")
	tr.Add("坏词")

	got, runTime := tr.BlockWord("a敏感b坏词c", "?")
	if got != "a?b?c" {
		t.Fatalf("BlockWord 结果 = %q, want %q", got, "a?b?c")
	}
	if runTime == "" {
		t.Fatalf("runTime 不应为空")
	}

	got, _ = tr.BlockWord("干净文本abc", "*")
	if got != "干净文本abc" {
		t.Fatalf("无敏感词文本应原样返回，实际 %q", got)
	}

	got, _ = tr.BlockWord("", "?")
	if got != "" {
		t.Fatalf("空文本应返回空，实际 %q", got)
	}
}

// BlockWord 在文本以“某个屏蔽词的前缀”结尾时会丢失结尾前的匹配字符，
// 这里记录当前实现的具体输出（只做行为快照，不代表该行为正确）。
func TestTrieBlockWordPartialSuffixAtEnd(t *testing.T) {
	tr := NewTrie()
	tr.Add("abc")
	got, _ := tr.BlockWord("xab", "?")
	if got != "xb" {
		t.Fatalf("当前实现对 'xab' 的输出 = %q，预期快照为 %q（疑似缺陷：结尾未完整匹配的前缀丢字符）", got, "xb")
	}
}

// 共享前缀的场景：当前实现命中短词“坏”后立即替换并回到 root，
// 不会继续匹配更长的“坏词”，输出中残留“词”（疑似缺陷，见报告）。
func TestTrieBlockWordSharedPrefixShortestMatch(t *testing.T) {
	tr := NewTrie()
	tr.Add("坏")
	tr.Add("坏词")
	got, _ := tr.BlockWord("坏词", "?")
	if got != "?词" {
		t.Fatalf("当前输出 = %q，快照预期 %q（短词优先，未匹配长词）", got, "?词")
	}
}

func TestTrieBlockWordNilRoot(t *testing.T) {
	tr := &Trie{}
	got, runTime := tr.BlockWord("任意文本", "*")
	if got != "" || runTime != "" {
		t.Fatalf("root 为 nil 时应返回空, 实际 %q %q", got, runTime)
	}
}

func TestTrieIsHave(t *testing.T) {
	tr := NewTrie()
	tr.Add("敏感")
	tr.Add("政治")

	if !tr.IsHave("这里包含敏感内容") {
		t.Fatalf("应检测到 敏感")
	}
	if tr.IsHave("干净内容") {
		t.Fatalf("干净内容不应命中")
	}
	tr.Add("abcd")
	if tr.IsHave("xab") {
		t.Fatalf("不完整词不应命中")
	}
}

func TestTrieBlockHaveList(t *testing.T) {
	tr := NewTrie()
	tr.Add("敏感")
	tr.Add("坏词")

	list := tr.BlockHaveList("敏感a坏词")
	if len(list) != 2 || list[0] != "敏感" || list[1] != "坏词" {
		t.Fatalf("BlockHaveList = %v, want [敏感 坏词]", list)
	}
	if list := tr.BlockHaveList("干净"); len(list) != 0 {
		t.Fatalf("干净文本不应返回命中词, 实际 %v", list)
	}
	if list := tr.BlockHaveList(""); list == nil || len(list) != 0 {
		t.Fatalf("空文本应返回空切片(非 nil), 实际 %v", list)
	}
}

// 共享前缀场景下 BlockHaveList 只返回短词“坏”，不返回“坏词”（疑似缺陷，见报告）。
func TestTrieBlockHaveListSharedPrefix(t *testing.T) {
	tr := NewTrie()
	tr.Add("坏")
	tr.Add("坏词")
	list := tr.BlockHaveList("坏词")
	if len(list) != 1 || list[0] != "坏" {
		t.Fatalf("当前输出 = %v，快照预期 [坏]（命中短词后立即重置，未匹配长词）", list)
	}
}

func TestWhiteWordTrie(t *testing.T) {
	// 使用独立实例，避免污染包级 WhiteWord
	w := newWhiteWordTrie()
	w.Insert("白名单")
	if !w.Search([]rune("白名单")) {
		t.Fatalf("已插入词应可搜到")
	}
	if w.Search([]rune("白名")) {
		t.Fatalf("不完整词不应命中")
	}
	if !w.StartsWith([]rune("白")) {
		t.Fatalf("StartsWith(白) 应为 true")
	}
	if w.StartsWith([]rune("黑")) {
		t.Fatalf("StartsWith(黑) 应为 false")
	}
	if !w.StartsWithRune('白') {
		t.Fatalf("StartsWithRune(白) 应为 true")
	}
	if w.StartsWithRune('黑') {
		t.Fatalf("StartsWithRune(黑) 应为 false")
	}

	w.Insert("白")
	w.Remove("白")
	if w.Search([]rune("白")) {
		t.Fatalf("删除 白 后不应命中")
	}
	if !w.Search([]rune("白名单")) {
		t.Fatalf("删除短词不应影响长词")
	}
	w.Remove("白名单")
	if w.Search([]rune("白名单")) {
		t.Fatalf("删除 白名单 后不应命中")
	}
	w.WordList() // 空实现，仅确保可调用
}

func TestWordMaps(t *testing.T) {
	wm := &wordMaps{words: make(map[string]struct{})}
	wm.Add("b")
	wm.Add("a")
	wm.Add("a") // 重复添加

	got := wm.Get()
	// 当前实现按字符串排序
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("Get = %v, want [a b]", got)
	}
	if !wm.IsHave("a") {
		t.Fatalf("IsHave(a) 应为 true")
	}
	if wm.IsHave("c") {
		t.Fatalf("IsHave(c) 应为 false")
	}
	wm.Del("a")
	if wm.IsHave("a") {
		t.Fatalf("删除后 IsHave(a) 应为 false")
	}
	if got := wm.Get(); len(got) != 1 || got[0] != "b" {
		t.Fatalf("删除后 Get = %v, want [b]", got)
	}
}

func TestWordMapsSave(t *testing.T) {
	t.Chdir(t.TempDir())
	wm := &wordMaps{words: make(map[string]struct{})}
	wm.Add("word1")
	wm.Add("word2")

	fileName := "words.dat"
	wm.Save(fileName) // 异步写文件

	deadline := time.Now().Add(3 * time.Second)
	var data []byte
	for time.Now().Before(deadline) {
		var err error
		if data, err = os.ReadFile(fileName); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(data) == 0 {
		t.Fatalf("Save 未能在 3 秒内写出文件")
	}
	// Save 使用 zlib 压缩，用 common/utils.Decompress 还原
	content := utils.Decompress(data)
	if !strings.Contains(content, "word1") || !strings.Contains(content, "word2") {
		t.Fatalf("解压后的文件内容 = %q，应包含 word1/word2", content)
	}
}

func TestNewWordTypes(t *testing.T) {
	if _, ok := NewWord(WhiteWordKey).(*whiteWord); !ok {
		t.Fatalf("NewWord(WhiteWordKey) 应返回 *whiteWord")
	}
	if _, ok := NewWord(BlockWordKey).(*blockWord); !ok {
		t.Fatalf("NewWord(BlockWordKey) 应返回 *blockWord")
	}
	if _, ok := NewWord("other").(*blockWord); !ok {
		t.Fatalf("NewWord(其它 key) 应默认返回 *blockWord")
	}
}

// 依赖 redis 的部分：本环境 redis 不可达，显式 skip。
func TestRedisWordStorageSkip(t *testing.T) {
	t.Skip("redis 不可达：addWord/getWord/delWord 依赖 conn.RedisConn()，连接失败会 panic，跳过")
}
