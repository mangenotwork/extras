package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mangenotwork/extras/apps/MinioClient/model"
	"github.com/minio/minio-go/v6"
)

type httpOut struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

func parseOut(t *testing.T, rec *httptest.ResponseRecorder) httpOut {
	t.Helper()
	var out httpOut
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是合法 JSON: %v, body=%q", err, rec.Body.String())
	}
	return out
}

func TestHasConnWithoutMinio(t *testing.T) {
	old := model.MinioClient
	defer func() { model.MinioClient = old }()
	model.MinioClient = nil

	rec := httptest.NewRecorder()
	HasConn(rec, httptest.NewRequest(http.MethodGet, "/hasConn", nil))
	out := parseOut(t, rec)
	var msg string
	if err := json.Unmarshal(out.Data, &msg); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if msg != "连接失败!" {
		t.Fatalf("MinioClient 为 nil 时应返回 连接失败!, 实际 %q", msg)
	}
}

func TestHasConnWithClient(t *testing.T) {
	old := model.MinioClient
	defer func() { model.MinioClient = old }()
	// HasConn 只做非 nil 判断，用零值 client 即可
	model.MinioClient = &minio.Client{}

	rec := httptest.NewRecorder()
	HasConn(rec, httptest.NewRequest(http.MethodGet, "/hasConn", nil))
	out := parseOut(t, rec)
	var msg string
	if err := json.Unmarshal(out.Data, &msg); err != nil {
		t.Fatalf("data 反序列化失败: %v", err)
	}
	if msg != "连接成功!" {
		t.Fatalf("MinioClient 非 nil 时应返回 连接成功!, 实际 %q", msg)
	}
}

func TestError(t *testing.T) {
	rec := httptest.NewRecorder()
	Error(rec, httptest.NewRequest(http.MethodGet, "/err", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

// BucketAdd/BucketList/BucketFiles/Upload/Hello 依赖真实 minio 服务或会因业务代码
// 在错误分支继续解引用而 panic（Upload 在 FormFile 出错时 defer file.Close() 会 nil panic），
// 本环境 MinIO 不可达，显式 skip。
func TestMinioNetworkHandlersSkip(t *testing.T) {
	t.Skip("MinIO 服务不可达：BucketAdd/BucketList/BucketFiles/Upload/Hello 依赖真实 minio 连接；Upload 缺文件时还会 panic，跳过")
}
