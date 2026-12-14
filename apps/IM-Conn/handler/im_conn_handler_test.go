package handler

// Handler tests for IM-Conn. The Login/AuthToken paths need the IM-User gRPC
// service, which is unreachable here: only the local address resolution and the
// fail-fast error branches are asserted. Command dispatch is driven with fake
// connections (net.Pipe / a real websocket pair on 127.0.0.1 / loopback UDP).

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/mangenotwork/extras/apps/IM-Conn/model"
	"github.com/mangenotwork/extras/common/conf"
	commonjwt "github.com/mangenotwork/extras/common/jwt"
)

func TestMain(m *testing.M) {
	conf.Arg.Jwt = &conf.Jwt{Secret: "im-conn-handler-secret", Expire: 3600}
	m.Run()
}

func newToken(t *testing.T, uid string) string {
	t.Helper()
	j := commonjwt.NewJWT()
	j.AddClaims("uid", uid)
	token, err := j.Token()
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	return token
}

func decodeFrame(t *testing.T, b []byte) model.CmdData {
	t.Helper()
	var c model.CmdData
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatalf("invalid frame %q: %v", string(b), err)
	}
	return c
}

// ---------------------------------------------------------------------------
// grpc address resolution + fail fast
// ---------------------------------------------------------------------------

func TestImUserGRPCAddr(t *testing.T) {
	const defaultAddr = "192.168.0.9:29128"

	os.Unsetenv("IM_USER_GRPC_ADDR")
	if got := imUserGRPCAddr(); got != defaultAddr {
		t.Fatalf("default addr: want %q got %q", defaultAddr, got)
	}

	t.Cleanup(func() { os.Unsetenv("IM_USER_GRPC_ADDR") })
	if err := os.Setenv("IM_USER_GRPC_ADDR", "127.0.0.1:1"); err != nil {
		t.Fatalf("setenv: %v", err)
	}
	if got := imUserGRPCAddr(); got != "127.0.0.1:1" {
		t.Fatalf("env override: want 127.0.0.1:1 got %q", got)
	}
}

func TestAuthTokenGRPCFailure(t *testing.T) {
	// A closed loopback port makes the gRPC dial fail fast; the handler must
	// return an error instead of blocking forever.
	t.Cleanup(func() { os.Unsetenv("IM_USER_GRPC_ADDR") })
	if err := os.Setenv("IM_USER_GRPC_ADDR", "127.0.0.1:1"); err != nil {
		t.Fatalf("setenv: %v", err)
	}
	done := make(chan struct{})
	var uid string
	var err error
	go func() {
		defer close(done)
		uid, err = AuthToken("some-token")
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("AuthToken did not fail fast against a closed grpc port")
	}
	if err == nil {
		t.Fatalf("expected error, got uid=%q", uid)
	}
	if uid != "" {
		t.Fatalf("uid must be empty on error, got %q", uid)
	}
}

func TestLoginGRPCFailure(t *testing.T) {
	t.Cleanup(func() { os.Unsetenv("IM_USER_GRPC_ADDR") })
	if err := os.Setenv("IM_USER_GRPC_ADDR", "127.0.0.1:1"); err != nil {
		t.Fatalf("setenv: %v", err)
	}
	done := make(chan struct{})
	var uid, token string
	var err error
	go func() {
		defer close(done)
		uid, token, err = Login("acct", "pass")
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Login did not fail fast against a closed grpc port")
	}
	if err == nil {
		t.Fatalf("expected error, got uid=%q token=%q", uid, token)
	}
	if uid != "" || token != "" {
		t.Fatalf("uid/token must be empty on error, got %q/%q", uid, token)
	}
}

// ---------------------------------------------------------------------------
// TcpHandler
// ---------------------------------------------------------------------------

func TestTcpHandlerHeartBeatValidToken(t *testing.T) {
	uid := "1001"
	token := newToken(t, uid)
	clientSide, serverSide := net.Pipe()
	defer clientSide.Close()
	defer serverSide.Close()

	client := &model.TcpClient{
		Conn:      clientSide,
		UserID:    uid,
		HeartBeat: make(chan []byte, 1),
	}
	TcpHandler(client, &model.CmdData{Cmd: "HeartBeat", Data: token})
	select {
	case got := <-client.HeartBeat:
		if string(got) != "1" {
			t.Fatalf("heartbeat value: %q", string(got))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("heartbeat was not pushed into the channel")
	}
	_ = serverSide
}

func TestTcpHandlerHeartBeatInvalidToken(t *testing.T) {
	clientSide, serverSide := net.Pipe()
	defer clientSide.Close()
	defer serverSide.Close()
	client := &model.TcpClient{
		Conn:      clientSide,
		UserID:    "1001",
		HeartBeat: make(chan []byte, 1),
	}
	got := make(chan model.CmdData, 1)
	go func() {
		buf := make([]byte, 256)
		_ = serverSide.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, err := serverSide.Read(buf)
		if err != nil {
			return
		}
		got <- decodeFrame(t, buf[:n])
	}()
	TcpHandler(client, &model.CmdData{Cmd: "HeartBeat", Data: "bad-token"})
	select {
	case frame := <-got:
		if frame.Cmd != "Error" || frame.Data != "Token err" {
			t.Fatalf("unexpected error frame: %+v", frame)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no error frame received")
	}
	select {
	case <-client.HeartBeat:
		t.Fatal("invalid token must not push a heartbeat")
	default:
	}
}

func TestTcpHandlerLoginInvalidPayload(t *testing.T) {
	// A non-object payload makes LoginCmd.Serialize fail, so the handler returns
	// before touching gRPC.
	clientSide, serverSide := net.Pipe()
	defer clientSide.Close()
	defer serverSide.Close()
	client := &model.TcpClient{Conn: clientSide, HeartBeat: make(chan []byte, 1)}
	TcpHandler(client, &model.CmdData{Cmd: "Login", Data: "not-an-object"})
	if client.UserID != "" {
		t.Fatalf("user id must stay empty, got %q", client.UserID)
	}
	_ = serverSide
}

func TestTcpHandlerUnknownCommand(t *testing.T) {
	client := &model.TcpClient{HeartBeat: make(chan []byte, 1)}
	TcpHandler(client, &model.CmdData{Cmd: "Nope"}) // no branch: no-op
	if client.UserID != "" {
		t.Fatal("unknown command must not mutate the client")
	}
}

// ---------------------------------------------------------------------------
// WsHandler
// ---------------------------------------------------------------------------

func wsClientPair(t *testing.T) (*httptest.Server, *websocket.Conn, <-chan []byte) {
	t.Helper()
	received := make(chan []byte, 4)
	up := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			received <- data
		}
	}))
	url := "ws" + strings.TrimPrefix(srv.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		srv.Close()
		t.Fatalf("dial: %v", err)
	}
	return srv, conn, received
}

func TestWsHandlerHeartBeatValidToken(t *testing.T) {
	uid := "2002"
	token := newToken(t, uid)

	srv, conn, _ := wsClientPair(t)
	defer srv.Close()
	defer conn.Close()

	wsc := &model.WsClient{Conn: conn, UserID: uid, HeartBeat: make(chan []byte, 1)}
	WsHandler(wsc, &model.CmdData{Cmd: "HeartBeat", Data: token})
	select {
	case got := <-wsc.HeartBeat:
		if string(got) != "1" {
			t.Fatalf("heartbeat value: %q", string(got))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("heartbeat was not pushed into the channel")
	}
}

func TestWsHandlerHeartBeatInvalidToken(t *testing.T) {
	srv, conn, received := wsClientPair(t)
	defer srv.Close()
	defer conn.Close()

	wsc := &model.WsClient{Conn: conn, UserID: "2002", HeartBeat: make(chan []byte, 1)}
	WsHandler(wsc, &model.CmdData{Cmd: "HeartBeat", Data: "bad"})
	select {
	case frame := <-received:
		var c model.CmdData
		if err := json.Unmarshal(frame, &c); err != nil {
			t.Fatalf("invalid frame: %v", err)
		}
		if c.Cmd != "Error" || c.Data != "Token err" {
			t.Fatalf("unexpected frame: %+v", c)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no error frame received")
	}
}

// ---------------------------------------------------------------------------
// UdpHandler
// ---------------------------------------------------------------------------

func TestUdpHandlerHelloBadToken(t *testing.T) {
	listener, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()
	peer, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("listen peer: %v", err)
	}
	defer peer.Close()

	client := model.UdpClient{
		Conn:        peer.LocalAddr().(*net.UDPAddr),
		UDPListener: listener,
	}
	UdpHandler(client, &model.CmdData{Cmd: "Hello", Token: "bad-token"})

	buf := make([]byte, 256)
	_ = peer.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, _, err := peer.ReadFromUDP(buf)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var c model.CmdData
	if err := json.Unmarshal(buf[:n], &c); err != nil {
		t.Fatalf("invalid frame: %v", err)
	}
	if c.Cmd != "Error" {
		t.Fatalf("unexpected frame: %+v", c)
	}
	if msg, _ := c.Data.(string); msg != "token is error!" {
		t.Fatalf("unexpected error message: %+v", c)
	}
}

func TestUdpHandlerLoginInvalidPayload(t *testing.T) {
	listener, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()
	client := model.UdpClient{UDPListener: listener}
	// data is a string => Serialize fails => early return, no gRPC attempt.
	UdpHandler(client, &model.CmdData{Cmd: "Login", Data: "not-an-object"})
	if client.UserID != "" {
		t.Fatalf("user id must stay empty, got %q", client.UserID)
	}
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------
