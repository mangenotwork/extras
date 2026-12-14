package main

import "testing"

// 只有 main 入口，main 里依赖配置与网络服务并最终 select{} 阻塞，无业务逻辑可测。
func TestMainSkip(t *testing.T) {
	t.Skip("MinioClient 仅 main 入口，依赖配置/MinIO 服务/阻塞 select，无导出业务逻辑可测，跳过")
}
