package model

import (
	"fmt"
	"testing"
)

func TestShortLinkNoListBranches(t *testing.T) {
	// OpenWhiteList=false / OpenBlockList=false 时不会访问 redis
	sl := &ShortLink{}
	if !sl.IsWhiteList("1.2.3.4") {
		t.Fatalf("未开启白名单时 IsWhiteList 应返回 true")
	}
	if sl.IsBlockList("1.2.3.4") {
		t.Fatalf("未开启黑名单时 IsBlockList 应返回 false")
	}
}

func TestShortLinkKeyTemplates(t *testing.T) {
	if got := fmt.Sprintf(ShortLinkInfoKey, "/abc"); got != "link:/abc:i" {
		t.Fatalf("info key = %q", got)
	}
	if got := fmt.Sprintf(ShortLinkBlockListKey, "/abc"); got != "link:/abc:b" {
		t.Fatalf("block list key = %q", got)
	}
	if got := fmt.Sprintf(ShortLinkWhiteListKey, "/abc"); got != "link:/abc:w" {
		t.Fatalf("white list key = %q", got)
	}
}

// 本包仅使用常量与结构体，redis 相关的方法（Save/Get/Del/ViewAdd/IsWhiteList(开启时) 等）跳过。
func TestRedisDependentModelSkip(t *testing.T) {
	t.Skip("redis 不可达：ShortLink.Save/Get/Del/ViewAdd 及开启黑白名单后的 IsWhiteList/IsBlockList 均调用 conn.RedisConn()，跳过")
}
