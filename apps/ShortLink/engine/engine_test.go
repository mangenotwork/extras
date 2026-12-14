package engine

import "testing"

// engine 中的 StartHttp/StartRpcServer/StartJobServer 依赖端口、etcd/grpc 与 redis，无法在无外部服务环境启动。
func TestStartersSkip(t *testing.T) {
	t.Skip("StartHttp 需要绑定 conf.Arg.HttpServer.Prod 端口；StartRpcServer 依赖 etcd/grpc；StartJobServer 依赖 redis，本环境不可用，跳过")
}
