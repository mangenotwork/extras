package model

// Unit tests for the IM-Conn model package: command payload codec, JWT based
// token verification, the heartbeat cache and the three hash tables used to hold
// live connections. No network service is needed.

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/mangenotwork/extras/common/conf"
	commonjwt "github.com/mangenotwork/extras/common/jwt"
)

func TestMain(m *testing.M) {
	conf.Arg.Jwt = &conf.Jwt{Secret: "im-conn-test-secret", Expire: 3600}
	m.Run()
}

func newToken(t *testing.T, uid string) string {
	t.Helper()
	j := commonjwt.NewJWT()
	j.AddClaims("uid", uid)
	j.AddClaims("name", "tester")
	token, err := j.Token()
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	return token
}

// ---------------------------------------------------------------------------
// cmd_data.go
// ---------------------------------------------------------------------------

func TestCmdDataByteRoundTrip(t *testing.T) {
	c := NewCmdData()
	b := c.SendCmd("Token", "abc")
	var got CmdData
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("invalid json: %v (%s)", err, string(b))
	}
	if got.Cmd != "Token" || got.Data != "abc" {
		t.Fatalf("unexpected payload: %+v", got)
	}
}

func TestCmdDataSendMsg(t *testing.T) {
	c := NewCmdData()
	b := c.SendMsg("error", 1001)
	var got CmdData
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if got.Msg != "error" {
		t.Fatalf("msg: want error got %q", got.Msg)
	}
}

func TestCmdDataByteMarshalError(t *testing.T) {
	c := &CmdData{Cmd: "bad", Data: make(chan int)}
	b := c.Byte()
	if len(b) == 0 {
		t.Fatal("fallback bytes must not be empty")
	}
	var got CmdData
	if err := json.Unmarshal(b, &got); err == nil {
		t.Fatalf("expected non json fallback, got %s", string(b))
	}
}

func TestCmdDataVerifyToken(t *testing.T) {
	token := newToken(t, "1001")
	cases := []struct {
		name  string
		token string
		uid   int64
		want  bool
	}{
		{"matching uid", token, 1001, true},
		{"other uid", token, 1002, false},
		{"empty token", "", 1001, false},
		{"garbage token", "not.a.jwt", 1001, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &CmdData{Token: tc.token}
			if got := c.VerifyToken(tc.uid); got != tc.want {
				t.Fatalf("VerifyToken(%d): want %v got %v", tc.uid, tc.want, got)
			}
		})
	}
}

func TestCmdDataGetUid(t *testing.T) {
	token := newToken(t, "2002")
	if got := (&CmdData{Token: token}).GetUid(); got != "2002" {
		t.Fatalf("GetUid: want 2002 got %q", got)
	}
	if got := (&CmdData{Token: "bad"}).GetUid(); got != "" {
		t.Fatalf("GetUid for invalid token: want empty got %q", got)
	}
	if got := (&CmdData{}).GetUid(); got != "" {
		t.Fatalf("GetUid without token: want empty got %q", got)
	}
}

// ---------------------------------------------------------------------------
// heartbeat_cache.go
// ---------------------------------------------------------------------------

func TestTCPHeartBeatCache(t *testing.T) {
	c := &TCPHeartBeatCache{}
	if c.Has("tok") {
		t.Fatal("cache should start empty")
	}
	c.Add("tok")
	if !c.Has("tok") {
		t.Fatal("token not added")
	}
	c.Del("tok")
	if c.Has("tok") {
		t.Fatal("token not deleted")
	}
	// deleting an absent token must not panic
	c.Del("absent")
}

// ---------------------------------------------------------------------------
// tcp.go / udp.go / ws.go hash tables
// ---------------------------------------------------------------------------

func TestHashSize(t *testing.T) {
	if HashSize != 10 {
		t.Fatalf("HashSize: want 10 got %d", HashSize)
	}
}

func TestTcpHashTable(t *testing.T) {
	table := InitTcpConnTable()
	if table == nil || table.Size != int64(HashSize) || table.Table == nil {
		t.Fatalf("unexpected table: %+v", table)
	}
	c := &TcpClient{UserID: "1001", IP: "127.0.0.1"}
	table.Insert(c)
	got, err := table.Get("1001")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != c {
		t.Fatalf("Get returned a different client: %+v", got)
	}
	if _, err := table.Get("2002"); err == nil {
		t.Fatal("expected not-found error")
	}
	table.Del(c)
	if _, err := table.Get("1001"); err == nil {
		t.Fatal("client not deleted")
	}
	// delete twice must not panic
	table.Del(c)
}

func TestTcpHashTableNonNumericUid(t *testing.T) {
	table := InitTcpConnTable()
	c := &TcpClient{UserID: "not-a-number"}
	table.Insert(c)
	got, err := table.Get("not-a-number")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != c {
		t.Fatal("client lost for non numeric uid")
	}
}

func TestTcpHashTableSameBucket(t *testing.T) {
	table := InitTcpConnTable()
	a := &TcpClient{UserID: "11"}
	b := &TcpClient{UserID: "21"} // 11%10 == 21%10 == 1
	table.Insert(a)
	table.Insert(b)
	ga, _ := table.Get("11")
	gb, _ := table.Get("21")
	if ga != a || gb != b {
		t.Fatal("hash bucket collision corrupted entries")
	}
}

func TestUdpHashTable(t *testing.T) {
	table := InitUdpConnTable()
	c := &UdpClient{UserID: "3003", IP: "127.0.0.1"}
	table.Insert(c)
	got, err := table.Get("3003")
	if err != nil || got != c {
		t.Fatalf("Get: %v %+v", err, got)
	}
	table.Del(c)
	if _, err := table.Get("3003"); err == nil {
		t.Fatal("client not deleted")
	}
}

func TestWsHashTable(t *testing.T) {
	table := InitWsConnTable()
	c := &WsClient{UserID: "4004", IP: "127.0.0.1"}
	table.Insert(c)
	got, err := table.Get("4004")
	if err != nil || got != c {
		t.Fatalf("Get: %v %+v", err, got)
	}
	table.Del(c)
	if _, err := table.Get("4004"); err == nil {
		t.Fatal("client not deleted")
	}
}

func TestTableSingletons(t *testing.T) {
	if WsClientTable() == nil || WsClientTable() != WsClientTable() {
		t.Fatal("WsClientTable must be a stable singleton")
	}
	if TcpClientTable() == nil || TcpClientTable() != TcpClientTable() {
		t.Fatal("TcpClientTable must be a stable singleton")
	}
	if UdpClientTable() == nil || UdpClientTable() != UdpClientTable() {
		t.Fatal("UdpClientTable must be a stable singleton")
	}
	if WsClientTable().Size != int64(HashSize) || TcpClientTable().Size != int64(HashSize) || UdpClientTable().Size != int64(HashSize) {
		t.Fatal("table sizes must match HashSize")
	}
}

// ---------------------------------------------------------------------------
// connection objects: IP / conn accessors and Send
// ---------------------------------------------------------------------------

func TestTcpClientAccessorsAndSend(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	c := &TcpClient{Conn: a, IP: "1.2.3.4"}
	if c.GetIP() != "1.2.3.4" || c.GetConn() != a {
		t.Fatal("tcp accessors broken")
	}
	done := make(chan []byte, 1)
	go func() {
		buf := make([]byte, 64)
		_ = b.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, _ := b.Read(buf)
		done <- buf[:n]
	}()
	c.Send([]byte("ping"))
	if got := <-done; string(got) != "ping" {
		t.Fatalf("tcp send: %q", string(got))
	}
}

func TestUdpClientAccessorsAndSend(t *testing.T) {
	server, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer server.Close()
	peer, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("listen peer: %v", err)
	}
	defer peer.Close()

	c := &UdpClient{Conn: peer.LocalAddr().(*net.UDPAddr), IP: "5.6.7.8", UDPListener: server}
	if c.GetIP() != "5.6.7.8" || c.GetConn() == nil {
		t.Fatal("udp accessors broken")
	}
	done := make(chan []byte, 1)
	go func() {
		buf := make([]byte, 64)
		_ = peer.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, _, _ := peer.ReadFromUDP(buf)
		done <- buf[:n]
	}()
	c.Send([]byte("pong"))
	if got := <-done; string(got) != "pong" {
		t.Fatalf("udp send: %q", string(got))
	}
}

func newWSPair(t *testing.T) (*WsClient, <-chan []byte) {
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
	t.Cleanup(srv.Close)
	url := "ws" + strings.TrimPrefix(srv.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return &WsClient{Conn: conn, IP: "9.9.9.9"}, received
}

func TestWsClientAccessorsAndSend(t *testing.T) {
	c, received := newWSPair(t)
	if c.GetIP() != "9.9.9.9" || c.GetConn() == nil {
		t.Fatal("ws accessors broken")
	}
	c.Send([]byte("hello-ws"))
	select {
	case got := <-received:
		if string(got) != "hello-ws" {
			t.Fatalf("ws send: %q", string(got))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for websocket message")
	}
}
