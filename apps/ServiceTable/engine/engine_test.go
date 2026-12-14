package engine

import "testing"

// StartHttp 需要绑定 conf.Arg.HttpServer.Prod 端口，StartJobServer 读取 log.data 并启动协程，
// 均不适合在单元测试里启动。
func TestStartersSkip(t *testing.T) {
	t.Skip("StartHttp 需要真实端口与配置；StartJobServer 会启动后台协程读 log.data，跳过")
}
