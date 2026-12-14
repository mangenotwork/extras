package engine

// Engine level tests for IM-Conn. The TCP and UDP servers are bound to ephemeral
// loopback ports via a temporary conf.Arg.TcpServer/UdpServer override and
// driven with real packets. Login/AuthToken gRPC calls are avoided: only
// command paths that stay local are used.

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mangenotwork/extras/apps/IM-Conn/model"
	"github.com/mangenotwork/extras/common/conf"
	commonjwt "github.com/mangenotwork/extras/common/jwt"
)

func TestMain(m *testing.M) {
	conf.Arg.Jwt = &conf.Jwt{Secret: "im-conn-engine-secret", Expire: 3600}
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

func freeTCPPort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatalf("free port: %v", err)
	}
	defer l.Close()
	_, p, _ := net.SplitHostPort(l.Addr().String())
	return p
}

func freeUDPPort(t *testing.T) string {
	t.Helper()
	l, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("0.0.0.0"), Port: 0})
	if err != nil {
		t.Fatalf("free udp port: %v", err)
	}
	defer l.Close()
	_, p, _ := net.SplitHostPort(l.LocalAddr().String())
	return p
}

func readFrame(t *testing.T, c net.Conn) model.CmdData {
	t.Helper()
	buf := make([]byte, 4096)
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	n, err := c.Read(buf)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var cmd model.CmdData
	if err := json.Unmarshal(buf[:n], &cmd); err != nil {
		t.Fatalf("invalid frame %q: %v", string(buf[:n]), err)
	}
	return cmd
}

// ---------------------------------------------------------------------------
// TCP server
// ---------------------------------------------------------------------------

func TestRunTcpServerIllegalJSON(t *testing.T) {
	port := freeTCPPort(t)
	conf.Arg.TcpServer = &conf.TcpServer{Open: true, Prod: port}
	go RunTcpServer()

	deadline := time.Now().Add(3 * time.Second)
	var conn net.Conn
	var err error
	for time.Now().Before(deadline) {
		conn, err = net.Dial("tcp", "127.0.0.1:"+port)
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Write([]byte("not-json")); err != nil {
		t.Fatalf("write: %v", err)
	}
	frame := readFrame(t, conn)
	// CmdData.SendMsg(str, code) only assigns Msg: the code argument is ignored by
	// the production code, so the frame carries Code 0. Reported, not fixed.
	if frame.Msg != "非法数据格式" {
		t.Fatalf("unexpected frame: %+v", frame)
	}
	if frame.Code != 0 {
		t.Fatalf("code is expected to stay 0 with the current SendMsg implementation, got %d", frame.Code)
	}
}

func TestRunTcpServerHeartBeat(t *testing.T) {
	port := freeTCPPort(t)
	conf.Arg.TcpServer = &conf.TcpServer{Open: true, Prod: port}
	go RunTcpServer()

	deadline := time.Now().Add(3 * time.Second)
	var conn net.Conn
	var err error
	for time.Now().Before(deadline) {
		conn, err = net.Dial("tcp", "127.0.0.1:"+port)
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	// invalid token => the handler answers with an Error frame
	b, _ := json.Marshal(&model.CmdData{Cmd: "HeartBeat", Data: "bad-token"})
	if _, err := conn.Write(b); err != nil {
		t.Fatalf("write: %v", err)
	}
	frame := readFrame(t, conn)
	if frame.Cmd != "Error" {
		t.Fatalf("unexpected frame: %+v", frame)
	}
}

func TestRunTcpServerUnknownCommandNoReply(t *testing.T) {
	port := freeTCPPort(t)
	conf.Arg.TcpServer = &conf.TcpServer{Open: true, Prod: port}
	go RunTcpServer()

	deadline := time.Now().Add(3 * time.Second)
	var conn net.Conn
	var err error
	for time.Now().Before(deadline) {
		conn, err = net.Dial("tcp", "127.0.0.1:"+port)
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	// "Nope" hits no handler branch => no reply is expected. A read deadline
	// timeout proves that.
	b, _ := json.Marshal(&model.CmdData{Cmd: "Nope"})
	_, _ = conn.Write(b)
	buf := make([]byte, 64)
	_ = conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if _, err := conn.Read(buf); err == nil {
		t.Fatal("unknown command must not produce a reply")
	}
}

// ---------------------------------------------------------------------------
// UDP server
// ---------------------------------------------------------------------------

func TestRunUDPServerIllegalJSON(t *testing.T) {
	port := freeUDPPort(t)
	conf.Arg.UdpServer = &conf.UdpServer{Open: true, Prod: port}
	go RunUDPServer()

	c, err := net.Dial("udp", "127.0.0.1:"+port)
	if err != nil {
		t.Fatalf("dial udp: %v", err)
	}
	defer c.Close()
	time.Sleep(100 * time.Millisecond) // let the listener come up

	if _, err := c.Write([]byte("garbage")); err != nil {
		t.Fatalf("write: %v", err)
	}
	buf := make([]byte, 128)
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	n, err := c.Read(buf)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(buf[:n]) != "非法数据格式" {
		t.Fatalf("unexpected reply: %q", string(buf[:n]))
	}
}

func TestRunUDPServerHelloBadToken(t *testing.T) {
	port := freeUDPPort(t)
	conf.Arg.UdpServer = &conf.UdpServer{Open: true, Prod: port}
	go RunUDPServer()

	c, err := net.Dial("udp", "127.0.0.1:"+port)
	if err != nil {
		t.Fatalf("dial udp: %v", err)
	}
	defer c.Close()
	time.Sleep(100 * time.Millisecond)

	b, _ := json.Marshal(&model.CmdData{Cmd: "Hello", Token: "bad-token"})
	if _, err := c.Write(b); err != nil {
		t.Fatalf("write: %v", err)
	}
	buf := make([]byte, 256)
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	n, err := c.Read(buf)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var frame model.CmdData
	if err := json.Unmarshal(buf[:n], &frame); err != nil {
		t.Fatalf("invalid frame %q: %v", string(buf[:n]), err)
	}
	if frame.Cmd != "Error" {
		t.Fatalf("unexpected frame: %+v", frame)
	}
}

// ---------------------------------------------------------------------------
// ws.go
// ---------------------------------------------------------------------------

func TestErrHandler(t *testing.T) {
	w := httptest.NewRecorder()
	Err(w, httptest.NewRequest(http.MethodGet, "/ws", nil), 2001, errNonWS())
	body := w.Body.String()
	if !strings.Contains(body, `"code":2001`) {
		t.Fatalf("unexpected body: %s", body)
	}
}

type strErr string

func (s strErr) Error() string { return string(s) }

func errNonWS() error { return strErr("非websocket请求") }

func TestUpGraderCheckOrigin(t *testing.T) {
	cases := []struct {
		name   string
		method string
		path   string
		want   bool
	}{
		{"get ws", http.MethodGet, "/ws", true},
			{"post ws", http.MethodPost, "/ws", false},
		{"get other path", http.MethodGet, "/other", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.path, nil)
			if got := upGrader.CheckOrigin(r); got != tc.want {
				t.Fatalf("CheckOrigin(%s %s): want %v got %v", tc.method, tc.path, tc.want, got)
			}
		})
	}
}

func TestWsNonWebsocketRequest(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/ws", nil)
	Ws(w, r) // must answer with the error body and return without panicking
	if !strings.Contains(w.Body.String(), "非websocket请求") {
		t.Fatalf("unexpected body: %s", w.Body.String())
	}
}
