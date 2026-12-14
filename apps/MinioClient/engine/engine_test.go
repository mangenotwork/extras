package engine

import "testing"

// StartHttp 依赖端口，StartJob 依赖 MinIO 初始化，均不适合单元测试启动。
func TestStartersSkip(t *testing.T) {
	t.Skip("StartHttp 需要真实端口与配置；StartJob 依赖 MinIO 客户端初始化，跳过")
}
