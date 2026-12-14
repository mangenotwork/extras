package model

import (
	"testing"

	"github.com/mangenotwork/extras/common/conf"
)

func TestInitMinioClient(t *testing.T) {
	old := conf.Arg.Minio
	defer func() { conf.Arg.Minio = old }()

	conf.Arg.Minio = &conf.Minio{Host: "127.0.0.1:9000", Access: "access", Secret: "secret"}
	InitMinioClient()
	if MinioClient == nil {
		t.Fatalf("合法 endpoint 应创建 MinioClient")
	}

	// 非法 endpoint（端口非数字）会让 minio.New 报错，InitMinioClient 记录错误后返回 nil
	conf.Arg.Minio = &conf.Minio{Host: "127.0.0.1:not-a-port", Access: "a", Secret: "s"}
	InitMinioClient()
	if MinioClient != nil {
		t.Fatalf("非法 endpoint 时 MinioClient 应为 nil")
	}
}
