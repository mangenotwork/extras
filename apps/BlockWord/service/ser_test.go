package service

import (
	"testing"

	"github.com/mangenotwork/extras/apps/BlockWord/model"
)

// AddWord 在词已存在时会提前返回，不访问 redis。利用该分支覆盖 service 层。
func TestAddWordExistingEarlyReturn(t *testing.T) {
	word := "已有词测试"
	BlockWorkTrie.Add(word)
	defer func() { _ = BlockWorkTrie.RemoveWord(word) }()

	AddWord(word) // 已存在 -> 提前 return，不应 panic
	if !BlockWorkTrie.Search(word) {
		t.Fatalf("已存在词添加后应仍可搜到")
	}
}

// DelWord 在词不存在时会提前返回，不访问 redis。
func TestDelWordAbsentEarlyReturn(t *testing.T) {
	DelWord("不存在的屏蔽词测试") // 不存在 -> 提前 return，不应 panic
	if BlockWorkTrie.Search("不存在的屏蔽词测试") {
		t.Fatalf("不存在的词不应被搜索到")
	}
}

// WhiteAddWord 在词已存在时提前返回，不访问 redis。
func TestWhiteAddWordExistingEarlyReturn(t *testing.T) {
	word := "已有白名单词测试"
	model.WhiteWord.Insert(word)
	defer model.WhiteWord.Remove(word)

	WhiteAddWord(word) // 已存在 -> 提前 return
	if !model.WhiteWord.Search([]rune(word)) {
		t.Fatalf("白名单词应仍存在")
	}
}

// WhiteDelWord 在词不存在时提前返回，不访问 redis。
func TestWhiteDelWordAbsentEarlyReturn(t *testing.T) {
	WhiteDelWord("不存在的白名单词测试") // 不存在 -> 提前 return
	if model.WhiteWord.Search([]rune("不存在的白名单词测试")) {
		t.Fatalf("不存在的白名单词不应命中")
	}
}

// 以下函数新增/删除词时必然写 redis，本环境 redis 不可达，显式 skip。
func TestRedisDependentServiceSkip(t *testing.T) {
	t.Skip("redis 不可达：AddWord(新词)/DelWord(已存在)/GetWord/WhiteAddWord(新词)/WhiteDelWord(已存在)/InitWord 均会调用 conn.RedisConn()，跳过")
}
