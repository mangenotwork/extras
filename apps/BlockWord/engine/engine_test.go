package engine

import "testing"

// engine 中的 StartHttp/StartRpcServer/StartJobServer 都依赖真实配置、端口与 redis，
// 无法在无外部服务的环境里启动；这里显式 skip 并说明。
func TestStartersSkip(t *testing.T) {
	t.Skip("StartHttp 需要绑定 conf.Arg.HttpServer.Prod 端口；StartRpcServer 依赖 etcd/grpc；StartJobServer 的 service.InitWord 依赖 redis，本环境不可用，跳过")
}
