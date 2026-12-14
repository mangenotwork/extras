package grpc

import (
	"context"
	"fmt"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func TestNewClient(t *testing.T) {
	c, err := NewClient(ClientArg{
		ServiceAddr:  "127.0.0.1:1",
		EtcdAddr:     "127.0.0.1:2379,127.0.0.2:2379",
		ClientName:   "client-a",
		ServiceName:  "svc-a",
		ReqFuncName:  "Func",
		OpenLog:      true,
	})
	if err != nil {
		t.Fatalf("NewClient err = %v", err)
	}
	if c == nil {
		t.Fatalf("NewClient returned nil")
	}
	if c.serverAddr != "127.0.0.1:1" {
		t.Fatalf("serverAddr = %q", c.serverAddr)
	}
	if len(c.etcdAddr) != 2 {
		t.Fatalf("etcdAddr = %v", c.etcdAddr)
	}
	if c.clientName != "client-a" || c.serviceName != "svc-a" || c.reqFuncName != "Func" {
		t.Fatalf("client fields = %+v", c)
	}
	if !c.isLog {
		t.Fatalf("isLog = false, want true")
	}
	if c.retry != 20 {
		t.Fatalf("retry = %d, want 20", c.retry)
	}
	if c.times != 0 {
		t.Fatalf("times = %d, want 0", c.times)
	}
}

func TestNewClientEmptyServiceName(t *testing.T) {
	if _, err := NewClient(ClientArg{EtcdAddr: "127.0.0.1:2379"}); err == nil {
		t.Fatalf("NewClient with empty ServiceName expected error, got nil")
	}
}

// 实现为 strings.Split("", ",") => [""], 长度仍是 1, 因此不会报错(真实行为)
func TestNewClientEmptyEtcdAddrQuirk(t *testing.T) {
	c, err := NewClient(ClientArg{ServiceName: "svc"})
	if err != nil {
		t.Fatalf("NewClient with empty EtcdAddr err = %v (真实行为不报错)", err)
	}
	if len(c.etcdAddr) != 1 || c.etcdAddr[0] != "" {
		t.Fatalf("etcdAddr = %v, want [\"\"]", c.etcdAddr)
	}
}

// newClient 是懒连接, 不会因为地址不可达而返回错误
func TestNewClientLazyDial(t *testing.T) {
	conn, err := newClient("127.0.0.1:1")
	if err != nil {
		t.Fatalf("newClient err = %v", err)
	}
	if conn == nil {
		t.Fatalf("newClient returned nil conn")
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("conn.Close err = %v", err)
	}
}

func TestClientConn(t *testing.T) {
	c, err := NewClient(ClientArg{ServiceAddr: "127.0.0.1:1", EtcdAddr: "127.0.0.1:2379", ServiceName: "svc", ClientName: "c"})
	if err != nil {
		t.Fatalf("NewClient err = %v", err)
	}
	conn, ctx, err := c.Conn()
	if err != nil {
		t.Fatalf("Conn err = %v", err)
	}
	if conn == nil || ctx == nil {
		t.Fatalf("Conn returned conn=%v ctx=%v", conn, ctx)
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("conn.Close err = %v", err)
	}
}

func TestSetCtx(t *testing.T) {
	if got := setCtx("svc", "client", "func", nil); got != nil {
		t.Fatalf("setCtx(nil conn) = %v, want nil", got)
	}

	conn, err := newClient("127.0.0.1:1")
	if err != nil {
		t.Fatalf("newClient err = %v", err)
	}
	defer conn.Close()

	ctx := setCtx("svc-a", "client-a", "func-a", conn)
	if ctx == nil {
		t.Fatalf("setCtx returned nil")
	}
	md, ok := metadata.FromOutgoingContext(ctx)
	if !ok {
		t.Fatalf("outgoing metadata missing")
	}
	if got := getValue(md, "clientname"); got != "client-a" {
		t.Fatalf("clientname = %q, want client-a", got)
	}
	if got := getValue(md, "servicename"); got != "svc-a" {
		t.Fatalf("servicename = %q, want svc-a", got)
	}
	if got := getValue(md, "requestid"); got == "" {
		t.Fatalf("requestid is empty, want generated id")
	}
}

func TestUnaryInterceptorClient(t *testing.T) {
	conn, err := newClient("127.0.0.1:1")
	if err != nil {
		t.Fatalf("newClient err = %v", err)
	}
	defer conn.Close()

	ctx, _ := metadata.FromOutgoingContext(setCtx("svc", "client", "f", conn))
	ctx2 := setCtx("svc", "client", "f", conn)

	// invoker 成功
	err = unaryInterceptorClient(ctx2, "/svc/M", nil, nil, conn,
		func(ctx context.Context, method string, req, reply interface{}, cc *grpc.ClientConn, opts ...grpc.CallOption) error {
			return nil
		})
	if err != nil {
		t.Fatalf("unaryInterceptorClient success path err = %v", err)
	}

	// invoker 失败 -> 透传错误
	wantErr := fmt.Errorf("invoke err")
	err = unaryInterceptorClient(ctx2, "/svc/M", nil, nil, conn,
		func(ctx context.Context, method string, req, reply interface{}, cc *grpc.ClientConn, opts ...grpc.CallOption) error {
			return wantErr
		})
	if err != wantErr {
		t.Fatalf("unaryInterceptorClient err = %v, want %v", err, wantErr)
	}
	_ = ctx
}

// fakeClientStream 实现 grpc.ClientStream 用于客户端拦截器测试
type fakeClientStream struct {
	ctx context.Context
}

func (f *fakeClientStream) Header() (metadata.MD, error) { return metadata.MD{}, nil }
func (f *fakeClientStream) Trailer() metadata.MD         { return metadata.MD{} }
func (f *fakeClientStream) CloseSend() error             { return nil }
func (f *fakeClientStream) Context() context.Context     { return f.ctx }
func (f *fakeClientStream) SendMsg(m interface{}) error  { return nil }
func (f *fakeClientStream) RecvMsg(m interface{}) error  { return nil }

func TestStreamInterceptorClient(t *testing.T) {
	conn, err := newClient("127.0.0.1:1")
	if err != nil {
		t.Fatalf("newClient err = %v", err)
	}
	defer conn.Close()

	desc := &grpc.StreamDesc{StreamName: "s", ServerStreams: true}

	// streamer 成功 -> 返回包装后的 stream
	streamer := func(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, opts ...grpc.CallOption) (grpc.ClientStream, error) {
		return &fakeClientStream{ctx: context.Background()}, nil
	}
	s, err := streamInterceptorClient(context.Background(), desc, conn, "/svc/S", streamer)
	if err != nil {
		t.Fatalf("streamInterceptorClient err = %v", err)
	}
	if s == nil {
		t.Fatalf("streamInterceptorClient returned nil stream")
	}
	if _, ok := s.(*wrappedStreamClient); !ok {
		t.Fatalf("streamInterceptorClient did not wrap stream")
	}
	if err := s.CloseSend(); err != nil {
		t.Fatalf("wrapped CloseSend err = %v", err)
	}

	// streamer 失败 -> 返回 nil, err
	wantErr := fmt.Errorf("stream err")
	streamer = func(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, opts ...grpc.CallOption) (grpc.ClientStream, error) {
		return nil, wantErr
	}
	s, err = streamInterceptorClient(context.Background(), desc, conn, "/svc/S", streamer)
	if err != wantErr || s != nil {
		t.Fatalf("streamInterceptorClient err = %v stream = %v, want nil/%v", err, s, wantErr)
	}
}

func TestWrappedStreamClient(t *testing.T) {
	fake := &fakeClientStream{ctx: context.Background()}
	ws := newWrappedStreamClient(fake)
	if ws == nil {
		t.Fatalf("newWrappedStreamClient = nil")
	}
	if err := ws.SendMsg("msg"); err != nil {
		t.Fatalf("SendMsg err = %v", err)
	}
	if err := ws.RecvMsg("msg"); err != nil {
		t.Fatalf("RecvMsg err = %v", err)
	}
	// 包装对象持有原始 stream
	if ws.(*wrappedStreamClient).ClientStream != fake {
		t.Fatalf("wrappedStreamClient does not hold the original ClientStream")
	}
}

func TestClientMinRandSkip(t *testing.T) {
	// Min/Rand 依赖可用的 etcd, 本环境 etcd 不可达, 显式跳过
	t.Skip("Min/Rand require a reachable etcd cluster; skipped in this environment")
}
