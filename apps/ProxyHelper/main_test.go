package main

import "testing"

// main 只负责 conf.InitConf/logger.InitLogger 后调用 service.SockerRun()（阻塞监听 :8111），
// 无导出业务逻辑可测。
func TestMainSkip(t *testing.T) {
	t.Skip("ProxyHelper 仅 main 入口，调用阻塞的 service.SockerRun() 监听 :8111，无导出业务逻辑可测，跳过")
}
