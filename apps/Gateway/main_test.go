package main

import "testing"

// Gateway 只有 main 入口，且 main 依赖 conf.InitConf + 阻塞 select{}，
// 无业务逻辑可测。这里显式记录 skip，保证包可编译。
func TestGatewayMainSkip(t *testing.T) {
	t.Skip("Gateway 仅 main 入口（conf.InitConf/logger.InitLogger/engine 空桩/select{}），无导出业务逻辑可测，跳过")
}
