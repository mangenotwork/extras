package grpc

import (
	"context"
	"fmt"
	"net"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
)

// freePort 申请一个本地空闲端口(拿到后立即释放, 存在极小概率被占用, 调用方需重试)
func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port err = %v", err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	return port
}

func TestServerArgString(t *testing.T) {
	arg := ServerArg{IP: "127.0.0.1", Port: 8080}
	if got := arg.String(); got != "127.0.0.1:8080" {
		t.Fatalf("ServerArg.String() = %q, want 127.0.0.1:8080", got)
	}
	arg = ServerArg{IP: "0.0.0.0", Port: 1}
	if got := arg.String(); got != "0.0.0.0:1" {
		t.Fatalf("ServerArg.String() = %q", got)
	}
}

func TestNewServer(t *testing.T) {
	var (
		srv *Server
		err error
	)
	for i := 0; i < 5; i++ {
		port := freePort(t)
		srv, err = NewServer(ServerArg{
			IP:       "127.0.0.1",
			Port:     port,
			Name:     "unit-test-server",
			EtcdAddr: "127.0.0.1:2379,127.0.0.2:2379",
			Register: true,
		})
		if err == nil {
			break
		}
	}
	if err != nil {
		t.Fatalf("NewServer err = %v", err)
	}
	t.Cleanup(func() {
		if srv.Listener != nil {
			_ = srv.Listener.Close()
		}
	})
	if srv.Server == nil || srv.Listener == nil {
		t.Fatalf("NewServer returned empty server: %+v", srv)
	}
	if srv.Name != "unit-test-server" {
		t.Fatalf("Name = %q", srv.Name)
	}
	if srv.Port <= 0 {
		t.Fatalf("Port = %d, want > 0", srv.Port)
	}
	if len(srv.EtcdAddr) != 2 || srv.EtcdAddr[0] != "127.0.0.1:2379" || srv.EtcdAddr[1] != "127.0.0.2:2379" {
		t.Fatalf("EtcdAddr = %v, want 2 addrs", srv.EtcdAddr)
	}
	if !srv.isRegister {
		t.Fatalf("isRegister = false, want true")
	}
	if srv.Listener.Addr() == nil {
		t.Fatalf("Listener.Addr() = nil")
	}
}

func TestNewServerNoPort(t *testing.T) {
	if _, err := NewServer(ServerArg{IP: "127.0.0.1"}); err == nil {
		t.Fatalf("NewServer with port 0 expected error, got nil")
	}
	// 端口冲突也应返回错误
	port := freePort(t)
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatalf("listen err = %v", err)
	}
	defer l.Close()
	if _, err := NewServer(ServerArg{IP: "127.0.0.1", Port: port}); err == nil {
		t.Fatalf("NewServer on occupied port expected error, got nil")
	}
}

func TestServerSetters(t *testing.T) {
	srv := &Server{}
	if got := srv.SetName("n"); got != srv || srv.Name != "n" {
		t.Fatalf("SetName chain/result err: %+v", srv)
	}
	if got := srv.SetPort(1234); got != srv || srv.Port != 1234 {
		t.Fatalf("SetPort chain/result err: %+v", srv)
	}
	if got := srv.SetEtcdAddr("a:1,b:2,c:3"); got != srv {
		t.Fatalf("SetEtcdAddr chain err: %+v", srv)
	}
	if len(srv.EtcdAddr) != 3 || srv.EtcdAddr[0] != "a:1" || srv.EtcdAddr[2] != "c:3" {
		t.Fatalf("EtcdAddr = %v", srv.EtcdAddr)
	}
	if got := srv.OpenRegister(); got != srv || !srv.isRegister {
		t.Fatalf("OpenRegister chain/result err: %+v", srv)
	}
}

func TestServerNameKey(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"svc", "/svc/"},
		{"/svc", "/svc/"},
		{"svc/", "/svc/"},
		{"/svc/", "/svc/"},
		{"svc/sub", "/svc/sub/"},
	}
	for _, c := range cases {
		if got := serverNameKey(c.in); got != c.want {
			t.Errorf("serverNameKey(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// 空字符串会触发下标越界 panic (真实行为)
func TestServerNameKeyEmptyPanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("serverNameKey(\"\") expected panic, got none")
		}
	}()
	serverNameKey("")
}

func TestValid(t *testing.T) {
	if valid(nil) {
		t.Fatalf("valid(nil) = true, want false")
	}
	if valid([]string{}) {
		t.Fatalf("valid(empty) = true, want false")
	}
	if !valid([]string{"Bearer some-secret-token"}) {
		t.Fatalf("valid(valid token) = false, want true")
	}
	if valid([]string{"Bearer wrong"}) {
		t.Fatalf("valid(wrong token) = true, want false")
	}
	// TrimPrefix 不匹配时按原样比较, 所以不带 Bearer 前缀的合法 token 也会通过(真实行为)
	if !valid([]string{"some-secret-token"}) {
		t.Fatalf("valid(token without Bearer prefix) = false, want true (TrimPrefix 原样比较)")
	}
	if valid([]string{"Bearer "}) {
		t.Fatalf("valid(empty token) = true, want false")
	}
}

func TestGetValue(t *testing.T) {
	md := metadata.MD{"k": []string{"v"}}
	if got := getValue(md, "k"); got != "v" {
		t.Fatalf("getValue(k) = %q, want v", got)
	}
	if got := getValue(md, "missing"); got != "" {
		t.Fatalf("getValue(missing) = %q, want empty", got)
	}
	if got := getValue(metadata.MD{"k": []string{}}, "k"); got != "" {
		t.Fatalf("getValue(empty values) = %q, want empty", got)
	}
}

func TestByte2Int(t *testing.T) {
	cases := []struct {
		in   []byte
		want int
	}{
		{[]byte("12"), 12},
		{[]byte("-3"), -3},
		{[]byte("0"), 0},
		{[]byte("abc"), 0},
		{[]byte(""), 0},
	}
	for _, c := range cases {
		if got := byte2int(c.in); got != c.want {
			t.Errorf("byte2int(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestUnaryInterceptor(t *testing.T) {
	ctx := context.Background()
	ctx = peer.NewContext(ctx, &peer.Peer{Addr: &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 5000}})
	ctx = metadata.NewIncomingContext(ctx, metadata.Pairs(
		"clientname", "client-a",
		"servicename", "svc-a",
		"requestid", "req-1",
	))
	info := &grpc.UnaryServerInfo{FullMethod: "/svc/Method"}

	// 正常返回
	res, err := unaryInterceptor(ctx, "req", info, func(ctx context.Context, req interface{}) (interface{}, error) {
		return "resp", nil
	})
	if err != nil {
		t.Fatalf("unaryInterceptor err = %v", err)
	}
	if res != "resp" {
		t.Fatalf("unaryInterceptor res = %v, want resp", res)
	}

	// handler 返回错误时透传
	wantErr := fmt.Errorf("handler err")
	_, err = unaryInterceptor(ctx, "req", info, func(ctx context.Context, req interface{}) (interface{}, error) {
		return nil, wantErr
	})
	if err != wantErr {
		t.Fatalf("unaryInterceptor err = %v, want %v", err, wantErr)
	}
}

// 缺少 peer 信息时 unaryInterceptor 会 nil 解引用 panic (真实行为)
func TestUnaryInterceptorNoPeerPanics(t *testing.T) {
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("clientname", "c"))
	info := &grpc.UnaryServerInfo{FullMethod: "/svc/Method"}
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("unaryInterceptor without peer expected panic, got none")
		}
	}()
	_, _ = unaryInterceptor(ctx, nil, info, func(ctx context.Context, req interface{}) (interface{}, error) {
		return nil, nil
	})
}

// fakeServerStream 实现 grpc.ServerStream 用于拦截器测试
type fakeServerStream struct {
	ctx context.Context
}

func (f *fakeServerStream) SetHeader(m metadata.MD) error  { return nil }
func (f *fakeServerStream) SendHeader(m metadata.MD) error { return nil }
func (f *fakeServerStream) SetTrailer(m metadata.MD)      {}
func (f *fakeServerStream) Context() context.Context     { return f.ctx }
func (f *fakeServerStream) SendMsg(m interface{}) error  { return nil }
func (f *fakeServerStream) RecvMsg(m interface{}) error  { return nil }

func TestStreamInterceptor(t *testing.T) {
	info := &grpc.StreamServerInfo{FullMethod: "/svc/Stream"}

	// 没有 metadata
	err := streamInterceptor(nil, &fakeServerStream{ctx: context.Background()}, info,
		func(srv interface{}, ss grpc.ServerStream) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "missing metadata") {
		t.Fatalf("streamInterceptor(no metadata) err = %v, want missing metadata", err)
	}

	// 没有 authorization
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("clientname", "c"))
	err = streamInterceptor(nil, &fakeServerStream{ctx: ctx}, info,
		func(srv interface{}, ss grpc.ServerStream) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "invalid token") {
		t.Fatalf("streamInterceptor(no token) err = %v, want invalid token", err)
	}

	// 合法 token, handler 被调用
	called := false
	ctx = metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer some-secret-token"))
	err = streamInterceptor(nil, &fakeServerStream{ctx: ctx}, info,
		func(srv interface{}, ss grpc.ServerStream) error {
			called = true
			if _, ok := ss.(*wrappedStream); !ok {
				t.Errorf("streamInterceptor did not wrap ServerStream")
			}
			return nil
		})
	if err != nil {
		t.Fatalf("streamInterceptor(valid) err = %v", err)
	}
	if !called {
		t.Fatalf("streamInterceptor did not call handler")
	}

	// handler 返回错误
	wantErr := fmt.Errorf("stream handler err")
	err = streamInterceptor(nil, &fakeServerStream{ctx: ctx}, info,
		func(srv interface{}, ss grpc.ServerStream) error { return wantErr })
	if err != wantErr {
		t.Fatalf("streamInterceptor err = %v, want %v", err, wantErr)
	}
}

func TestWrappedStream(t *testing.T) {
	fake := &fakeServerStream{ctx: context.Background()}
	ws := newWrappedStream(fake)
	if ws == nil {
		t.Fatalf("newWrappedStream = nil")
	}
	if err := ws.SendMsg("msg"); err != nil {
		t.Fatalf("SendMsg err = %v", err)
	}
	if err := ws.RecvMsg("msg"); err != nil {
		t.Fatalf("RecvMsg err = %v", err)
	}
}
