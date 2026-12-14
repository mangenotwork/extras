package model

// Unit tests for the in-memory logic of the Push model package.
// No external service is required: the redis dependent helpers are driven
// against the in-process fake RESP server in fake_redis_test.go.

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/mangenotwork/extras/apps/Push/mq"
	"github.com/mangenotwork/extras/common/conf"
)

var fakeRedis *fakeRedisServer

func TestMain(m *testing.M) {
	s, err := newFakeRedisServer()
	if err != nil {
		fmt.Println("cannot start fake redis:", err)
		os.Exit(1)
	}
	fakeRedis = s
	host, port := s.hostPort()
	conf.Arg.Redis = &conf.Redis{
		Host:      host,
		Port:      port,
		DB:        0,
		MaxIdle:   10,
		MaxActive: 100,
	}
	code := m.Run()
	s.Close()
	os.Exit(code)
}

// resetRuntime clears all in-package global state and the fake redis store.
func resetRuntime() {
	fakeRedis.store.reset()
	TopicMap = make(map[string]*Topic)
	GroupMap = make(map[string]*Group)
	AllWsClient = make(map[string]*WsClient)
	AllTcpClient = make(map[string]*TcpClient)
	AllUdpClient = make(map[string]*UdpClient)
	UDPListener = nil
}

// fakeClient implements the model.Client interface for tests.
type fakeClient struct {
	ws  *WsClient
	tcp *TcpClient
	udp *UdpClient

	who  string
	msgs []string
	into string
}

func (c *fakeClient) SendMessage(str string)      { c.msgs = append(c.msgs, str) }
func (c *fakeClient) IntoAllClient(device string) { c.into = device }
func (c *fakeClient) GetWsConn() *WsClient        { return c.ws }
func (c *fakeClient) GetTcpConn() *TcpClient      { return c.tcp }
func (c *fakeClient) GetUdpConn() *UdpClient      { return c.udp }
func (c *fakeClient) Who() string                 { return c.who }

func (c *fakeClient) lastMsg() string {
	if len(c.msgs) == 0 {
		return ""
	}
	return c.msgs[len(c.msgs)-1]
}

// ---------------------------------------------------------------------------
// cmd_data.go
// ---------------------------------------------------------------------------

func TestCmdDataByte(t *testing.T) {
	cases := []struct {
		name string
		in   *CmdData
	}{
		{"string data", &CmdData{Cmd: "Message", Data: "hello"}},
		{"struct data", &CmdData{Cmd: "Auth", Data: AuthData{Device: "dev-1"}}},
		{"nil data", &CmdData{Cmd: "Ping"}},
		{"number data", &CmdData{Cmd: "N", Data: 42}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := tc.in.Byte()
			var got CmdData
			if err := json.Unmarshal(b, &got); err != nil {
				t.Fatalf("Byte() produced invalid json: %v (%s)", err, string(b))
			}
			if got.Cmd != tc.in.Cmd {
				t.Fatalf("cmd mismatch: want %q got %q", tc.in.Cmd, got.Cmd)
			}
		})
	}
}

func TestCmdDataByteMarshalError(t *testing.T) {
	// A channel cannot be marshalled to json: Byte() falls back to the error text.
	c := &CmdData{Cmd: "Bad", Data: make(chan int)}
	b := c.Byte()
	var decoded CmdData
	if err := json.Unmarshal(b, &decoded); err == nil {
		t.Fatalf("expected non json fallback, got %s", string(b))
	}
	if len(b) == 0 {
		t.Fatal("fallback bytes must not be empty")
	}
}

func TestCmdDataMsg(t *testing.T) {
	b := CmdDataMsg("payload")
	var got CmdData
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if got.Cmd != "Message" {
		t.Fatalf("cmd: want Message got %q", got.Cmd)
	}
	if got.Data != "payload" {
		t.Fatalf("data: want payload got %v", got.Data)
	}
}

func TestAuthDataJSON(t *testing.T) {
	var a AuthData
	if err := json.Unmarshal([]byte(`{"device":"dev-9"}`), &a); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if a.Device != "dev-9" {
		t.Fatalf("device: want dev-9 got %q", a.Device)
	}
}

// ---------------------------------------------------------------------------
// client.go
// ---------------------------------------------------------------------------

func TestNewClient(t *testing.T) {
	cases := []struct {
		clientType string
		wantWho    string
		wantNil    bool
	}{
		{"ws", "ws", false},
		{"tcp", "tcp", false},
		{"udp", "udp", false},
		{"", "", true},
		{"http", "", true},
		{"WS", "", true},
	}
	for _, tc := range cases {
		t.Run("type="+tc.clientType, func(t *testing.T) {
			c := NewClient(tc.clientType)
			if tc.wantNil {
				if c != nil {
					t.Fatalf("want nil client, got %T", c)
				}
				return
			}
			if c == nil {
				t.Fatalf("want client, got nil")
			}
			if c.Who() != tc.wantWho {
				t.Fatalf("who: want %q got %q", tc.wantWho, c.Who())
			}
		})
	}
}

func TestClientConstructorsAndSetters(t *testing.T) {
	ws := NewWsClient().SetIP("1.1.1.1")
	if ws.GetWsConn() != ws || ws.IP != "1.1.1.1" {
		t.Fatalf("ws client setter broken: %+v", ws)
	}
	if ws.GetTcpConn() != nil || ws.GetUdpConn() != nil {
		t.Fatal("ws client must not expose tcp/udp conn")
	}

	tcp := NewTcpClient().SetIP("2.2.2.2")
	if tcp.GetTcpConn() != tcp || tcp.IP != "2.2.2.2" {
		t.Fatalf("tcp client setter broken: %+v", tcp)
	}
	if tcp.GetWsConn() != nil || tcp.GetUdpConn() != nil {
		t.Fatal("tcp client must not expose ws/udp conn")
	}

	udp := NewUdpClient().SetIP("3.3.3.3")
	if udp.GetUdpConn() != udp || udp.IP != "3.3.3.3" {
		t.Fatalf("udp client setter broken: %+v", udp)
	}
	if udp.GetWsConn() != nil || udp.GetTcpConn() != nil {
		t.Fatal("udp client must not expose ws/tcp conn")
	}
}

func TestIntoAllClient(t *testing.T) {
	resetRuntime()
	ws := NewWsClient()
	ws.IntoAllClient("d1")
	tcp := NewTcpClient()
	tcp.IntoAllClient("d2")
	udp := NewUdpClient()
	udp.IntoAllClient("d3")

	if AllWsClient["d1"] != ws {
		t.Fatal("ws client not registered in AllWsClient")
	}
	if AllTcpClient["d2"] != tcp {
		t.Fatal("tcp client not registered in AllTcpClient")
	}
	if AllUdpClient["d3"] != udp {
		t.Fatal("udp client not registered in AllUdpClient")
	}
}

// ---------------------------------------------------------------------------
// tcp_client.go send paths (use net.Pipe so writes are consumed)
// ---------------------------------------------------------------------------

func readPipeAsCmd(t *testing.T, c net.Conn) CmdData {
	t.Helper()
	buf := make([]byte, 4096)
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, err := c.Read(buf)
	if err != nil {
		t.Fatalf("read pipe: %v", err)
	}
	var got CmdData
	if err := json.Unmarshal(buf[:n], &got); err != nil {
		t.Fatalf("invalid json on pipe: %v (%s)", err, string(buf[:n]))
	}
	return got
}

func TestTcpClientSendPaths(t *testing.T) {
	cases := []struct {
		name string
		do   func(*TcpClient)
		want string
	}{
		{"Send", func(c *TcpClient) { c.Send(CmdData{Cmd: "C", Data: "d"}) }, "C"},
		{"SendMessage", func(c *TcpClient) { c.SendMessage("text") }, "Message"},
		{"TopicSend", func(c *TcpClient) { c.TopicSend(&mq.MQMsg{Topic: "t1", Message: "m1"}) }, "TopicMessage"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clientSide, serverSide := net.Pipe()
			defer clientSide.Close()
			defer serverSide.Close()

			done := make(chan CmdData, 1)
			go func() { done <- readPipeAsCmd(t, serverSide) }()
			tcp := NewTcpClient().AddConn(clientSide)
			tc.do(tcp)
			got := <-done
			if got.Cmd != tc.want {
				t.Fatalf("cmd: want %q got %q", tc.want, got.Cmd)
			}
		})
	}
}

func TestTcpTopicSendNilClient(t *testing.T) {
	// nil receivers are documented as no-ops by the guards in topic.go
	var tcp *TcpClient
	tcp.TopicSend(&mq.MQMsg{Topic: "t"})
	var ws *WsClient
	ws.TopicSend(&mq.MQMsg{Topic: "t"})
	var udp *UdpClient
	udp.TopicSend(&mq.MQMsg{Topic: "t"})
}

// ---------------------------------------------------------------------------
// udp_client.go send paths
// ---------------------------------------------------------------------------

func newUDPPair(t *testing.T) (*UdpClient, *net.UDPConn) {
	t.Helper()
	server, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("listen udp: %v", err)
	}
	peer, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		server.Close()
		t.Fatalf("listen udp peer: %v", err)
	}
	UDPListener = server
	return &UdpClient{Conn: peer.LocalAddr().(*net.UDPAddr)}, peer
}

func TestUdpClientSendPaths(t *testing.T) {
	resetRuntime()
	cases := []struct {
		name string
		do   func(*UdpClient)
		want string
	}{
		{"Send", func(c *UdpClient) { c.Send(CmdData{Cmd: "C", Data: "d"}) }, "C"},
		{"SendMessage", func(c *UdpClient) { c.SendMessage("text") }, "Message"},
		{"TopicSend", func(c *UdpClient) { c.TopicSend(&mq.MQMsg{Topic: "t1"}) }, "TopicMessage"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, peer := newUDPPair(t)
			defer peer.Close()
			done := make(chan CmdData, 1)
			go func() {
				buf := make([]byte, 4096)
				_ = peer.SetReadDeadline(time.Now().Add(2 * time.Second))
				n, _, err := peer.ReadFromUDP(buf)
				if err != nil {
					done <- CmdData{Cmd: "read-error:" + err.Error()}
					return
				}
				var got CmdData
				_ = json.Unmarshal(buf[:n], &got)
				done <- got
			}()
			tc.do(client)
			got := <-done
			if got.Cmd != tc.want {
				t.Fatalf("cmd: want %q got %q", tc.want, got.Cmd)
			}
		})
	}
}

func TestUdpSendWithoutListener(t *testing.T) {
	resetRuntime()
	c := NewUdpClient().AddConn(&net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 9})
	// model.UDPListener is a package level global and the send paths dereference
	// it without a nil guard, so a nil listener panics today. This test pins the
	// current (unsafe) behaviour; see the report notes for the suspicion list.
	mustPanic(t, "Send with nil UDPListener", func() { c.Send(CmdData{Cmd: "x"}) })
	mustPanic(t, "SendMessage with nil UDPListener", func() { c.SendMessage("x") })
}

func mustPanic(t *testing.T, name string, f func()) {
	t.Helper()
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("%s: expected panic, got none", name)
		}
	}()
	f()
}

// ---------------------------------------------------------------------------
// ws_client.go send paths (real websocket over 127.0.0.1)
// ---------------------------------------------------------------------------

func newWSPair(t *testing.T) (*WsClient, <-chan []byte) {
	t.Helper()
	received := make(chan []byte, 8)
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

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial websocket: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return NewWsClient().AddConn(conn).SetIP("127.0.0.1"), received
}

func TestWsClientSendPaths(t *testing.T) {
	cases := []struct {
		name string
		do   func(*WsClient)
		want string
	}{
		{"Send", func(c *WsClient) { c.Send(CmdData{Cmd: "C", Data: "d"}) }, "C"},
		{"SendMessage", func(c *WsClient) { c.SendMessage("text") }, "Message"},
		{"TopicSend", func(c *WsClient) { c.TopicSend(&mq.MQMsg{Topic: "t1"}) }, "TopicMessage"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, received := newWSPair(t)
			tc.do(client)
			select {
			case data := <-received:
				var got CmdData
				if err := json.Unmarshal(data, &got); err != nil {
					t.Fatalf("invalid json from ws client: %v", err)
				}
				if got.Cmd != tc.want {
					t.Fatalf("cmd: want %q got %q", tc.want, got.Cmd)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("timeout waiting for websocket message")
			}
		})
	}
}

// ---------------------------------------------------------------------------
// topic.go
// ---------------------------------------------------------------------------

func TestTopicSendFanout(t *testing.T) {
	resetRuntime()
	topic := &Topic{
		Name:      "fanout",
		ID:        "fanout",
		WsClient:  make(map[string]*WsClient),
		TcpClient: make(map[string]*TcpClient),
		UdpClient: make(map[string]*UdpClient),
	}
	got := make(chan CmdData, 4)
	for i := 0; i < 2; i++ {
		a, b := net.Pipe()
		defer a.Close()
		defer b.Close()
		go func(r net.Conn) {
			buf := make([]byte, 4096)
			_ = r.SetReadDeadline(time.Now().Add(3 * time.Second))
			n, err := r.Read(buf)
			if err != nil {
				got <- CmdData{Cmd: "err:" + err.Error()}
				return
			}
			var c CmdData
			_ = json.Unmarshal(buf[:n], &c)
			got <- c
		}(b)
		dev := fmt.Sprintf("dev-%d", i)
		topic.TcpClient[dev] = &TcpClient{Conn: a}
	}
	msg := &mq.MQMsg{Topic: "fanout", Message: "hello", SendTime: "now"}
	topic.Send(msg)

	for i := 0; i < 2; i++ {
		select {
		case c := <-got:
			if c.Cmd != "TopicMessage" {
				t.Fatalf("fanout cmd: want TopicMessage got %q", c.Cmd)
			}
			data, ok := c.Data.(map[string]interface{})
			if !ok {
				t.Fatalf("fanout data type: %T", c.Data)
			}
			if data["topic"] != "fanout" || data["message"] != "hello" {
				t.Fatalf("fanout payload mismatch: %+v", data)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("timeout waiting for fanout message")
		}
	}
}

func TestTopicSendEmptyMaps(t *testing.T) {
	// nil / empty maps must not panic and must not block.
	topics := []*Topic{
		{},
		{Name: "t", WsClient: map[string]*WsClient{}, TcpClient: map[string]*TcpClient{}, UdpClient: map[string]*UdpClient{}},
	}
	for _, tp := range topics {
		tp.Send(&mq.MQMsg{Topic: "t"})
	}
}

func TestTopicSendNilClientEntries(t *testing.T) {
	resetRuntime()
	tp := &Topic{
		Name:      "nil-entry",
		TcpClient: map[string]*TcpClient{"d": nil},
		WsClient:  map[string]*WsClient{"d": nil},
		UdpClient: map[string]*UdpClient{"d": nil},
	}
	tp.Send(&mq.MQMsg{Topic: "nil-entry"})
}

func TestTopicDisconnection(t *testing.T) {
	resetRuntime()
	tp := &Topic{
		Name:      "disc",
		WsClient:  map[string]*WsClient{"d1": {}},
		TcpClient: map[string]*TcpClient{"d1": {}},
		UdpClient: map[string]*UdpClient{"d1": {}},
	}
	TopicMap["disc"] = tp
	TopicDisconnection("disc")
	if len(tp.WsClient) != 0 || len(tp.TcpClient) != 0 || len(tp.UdpClient) != 0 {
		t.Fatalf("maps not cleared: %d/%d/%d", len(tp.WsClient), len(tp.TcpClient), len(tp.UdpClient))
	}
	if tp.WsClient == nil || tp.TcpClient == nil || tp.UdpClient == nil {
		t.Fatal("maps must be re-created, not set to nil")
	}
	// unknown topic: no panic
	TopicDisconnection("missing")
}

// ---------------------------------------------------------------------------
// device.go: online state
// ---------------------------------------------------------------------------

func TestDeviceSetId(t *testing.T) {
	d := new(Device).SetId("dev-1")
	if d.ID != "dev-1" {
		t.Fatalf("id: want dev-1 got %q", d.ID)
	}
}

func TestDeviceOnlineState(t *testing.T) {
	resetRuntime()
	d := new(Device).SetId("dev-online")
	if d.OnLineState() {
		t.Fatal("device should start offline")
	}
	d.UpLine()
	if !d.OnLineState() {
		t.Fatal("device should be online after UpLine")
	}
	d.OffLine()
	if d.OnLineState() {
		t.Fatal("device should be offline after OffLine")
	}
}

// ---------------------------------------------------------------------------
// device.go: subscribe / cancel / discharge / get topic + group
// ---------------------------------------------------------------------------

func TestDeviceSubTopicAndCancelTopic(t *testing.T) {
	resetRuntime()
	// The service layer creates the topic key in redis (hash). EXISTS only
	// checks key presence, so a hash is the realistic fixture.
	fakeRedis.store.exec([]string{"HMSET", "topic:t1", "name", "t1"})

	d := new(Device).SetId("dev-sub")
	client := &fakeClient{tcp: &TcpClient{}} // non nil tcp view
	tp := &Topic{
		Name:      "t1",
		ID:        "t1",
		WsClient:  map[string]*WsClient{},
		TcpClient: map[string]*TcpClient{},
		UdpClient: map[string]*UdpClient{},
	}
	TopicMap["t1"] = tp

	if err := d.SubTopic(client, "t1"); err != nil {
		t.Fatalf("SubTopic: %v", err)
	}
	if _, ok := TopicMap["t1"].TcpClient["dev-sub"]; !ok {
		t.Fatal("device connection not registered on topic")
	}
	if got := GetTopicAllDevice("t1"); len(got) != 1 || got[0] != "dev-sub" {
		t.Fatalf("GetTopicAllDevice: %v", got)
	}
	has, err := GetTopicHasDevice("t1", "dev-sub")
	if err != nil || !has {
		t.Fatalf("GetTopicHasDevice: has=%v err=%v", has, err)
	}
	if got := d.AllTopic(); len(got) != 1 || got[0] != "t1" {
		t.Fatalf("AllTopic: %v", got)
	}

	if err := d.CancelTopic("t1"); err != nil {
		t.Fatalf("CancelTopic: %v", err)
	}
	if _, ok := TopicMap["t1"].TcpClient["dev-sub"]; ok {
		t.Fatal("device connection still registered after CancelTopic")
	}
	has, _ = GetTopicHasDevice("t1", "dev-sub")
	if has {
		t.Fatal("topic/all device entry not removed")
	}
}

func TestDeviceSubTopicMissingTopic(t *testing.T) {
	resetRuntime()
	d := new(Device).SetId("dev-miss")
	if err := d.SubTopic(&fakeClient{tcp: &TcpClient{}}, "no-such-topic"); err == nil {
		t.Fatal("expected error when subscribing to a missing topic")
	}
	if err := d.CancelTopic("no-such-topic"); err == nil {
		t.Fatal("expected error when cancelling a missing topic")
	}
}

func TestDeviceSubTopicCreatesTopicWhenMapEmpty(t *testing.T) {
	resetRuntime()
	fakeRedis.store.exec([]string{"HMSET", "topic:auto", "name", "auto"})
	d := new(Device).SetId("dev-auto")
	// TopicMap has no entry for the topic: SubTopic must create it.
	if err := d.SubTopic(&fakeClient{ws: NewWsClient()}, "auto"); err != nil {
		t.Fatalf("SubTopic: %v", err)
	}
	tp, ok := TopicMap["auto"]
	if !ok {
		t.Fatal("topic not created")
	}
	if _, ok := tp.WsClient["dev-auto"]; !ok {
		t.Fatal("ws connection not registered")
	}
	if tp.TcpClient == nil || tp.UdpClient == nil {
		t.Fatal("topic client maps must be initialised")
	}
}

func TestDeviceDischargeTopicAndGroup(t *testing.T) {
	resetRuntime()
	fakeRedis.store.addSet("d:dev-d:topic", "tp-a", "tp-b")
	fakeRedis.store.addSet("d:dev-d:group", "g-a")

	TopicMap["tp-a"] = &Topic{
		Name:      "tp-a",
		WsClient:  map[string]*WsClient{"dev-d": {}},
		TcpClient: map[string]*TcpClient{"dev-d": {}},
		UdpClient: map[string]*UdpClient{"dev-d": {}},
	}
	TopicMap["tp-b"] = &Topic{
		Name:      "tp-b",
		TcpClient: map[string]*TcpClient{"dev-d": {}},
	}
	GroupMap = map[string]*Group{
		"g-a": {
			Name:      "g-a",
			WsClient:  map[string]*WsClient{"dev-d": {}},
			TcpClient: map[string]*TcpClient{"dev-d": {}},
			UdpClient: map[string]*UdpClient{"dev-d": {}},
		},
	}

	// Characterization test for current production behaviour:
	// 1) rediscmd.SMEMBERS returns []interface{} whose members are []byte, so
	//    utils.Any2String(v) yields e.g. "[116 112 45 97]" instead of "tp-a".
	//    The topic branch therefore never matches TopicMap and deletes nothing.
	// 2) the group branch uses a bare v.(string) assertion, which panics for the
	//    exact same reason. See the report's suspicious-logic section.
	mustPanic(t, "Discharge group branch", func() {
		new(Device).SetId("dev-d").Discharge("tcp")
	})

	if len(TopicMap["tp-a"].TcpClient) == 0 || len(TopicMap["tp-b"].TcpClient) == 0 {
		t.Fatal("topic maps are expected to stay untouched by the current implementation")
	}
}

func TestDeviceDischargeUnknownConnType(t *testing.T) {
	resetRuntime()
	fakeRedis.store.addSet("d:dev-x:topic", "tp-x")
	TopicMap["tp-x"] = &Topic{TcpClient: map[string]*TcpClient{"dev-x": {}}}
	// no group set => the group branch is skipped and no panic is raised
	new(Device).SetId("dev-x").Discharge("http")
	if len(TopicMap["tp-x"].TcpClient) != 1 {
		t.Fatal("unknown connType must not discharge")
	}
}

func TestDeviceGetTopicFromRedis(t *testing.T) {
	resetRuntime()
	fakeRedis.store.addSet("d:dev-g:topic", "ta", "tb")
	client := &fakeClient{tcp: NewTcpClient(), ws: NewWsClient(), udp: NewUdpClient()}
	d := new(Device).SetId("dev-g")
	d.GetTopic(client)

	names := make([]string, 0, len(TopicMap))
	for k := range TopicMap {
		names = append(names, k)
	}
	sort.Strings(names)
	if len(names) != 2 || names[0] != "ta" || names[1] != "tb" {
		t.Fatalf("topics from redis: %v", names)
	}
	for _, name := range names {
		tp := TopicMap[name]
		if tp.WsClient["dev-g"] == nil || tp.TcpClient["dev-g"] == nil || tp.UdpClient["dev-g"] == nil {
			t.Fatalf("connection not registered on topic %q", name)
		}
	}
}

func TestDeviceGetGroupFromRedis(t *testing.T) {
	resetRuntime()
	fakeRedis.store.addSet("d:dev-gr:group", "g1")
	client := &fakeClient{tcp: NewTcpClient(), ws: NewWsClient()}
	// Characterization test: rediscmd.SMEMBERS hands back []byte members, so the
	// v.(string) assertion inside GetGroup panics with a real redis (and with the
	// in-process fake, which speaks the same wire protocol). Reported, not fixed.
	mustPanic(t, "GetGroup type assertion", func() {
		new(Device).SetId("dev-gr").GetGroup(client)
	})
}

func TestGetTopicAllDeviceAndHasDeviceEmpty(t *testing.T) {
	resetRuntime()
	if got := GetTopicAllDevice("nothing"); len(got) != 0 {
		t.Fatalf("want empty list, got %v", got)
	}
	has, err := GetTopicHasDevice("nothing", "nobody")
	if err != nil {
		t.Fatalf("GetTopicHasDevice: %v", err)
	}
	if has {
		t.Fatal("nobody should not be a member")
	}
}

func TestDeviceAllTopicEmpty(t *testing.T) {
	resetRuntime()
	if got := new(Device).SetId("dev-none").AllTopic(); len(got) != 0 {
		t.Fatalf("want empty list, got %v", got)
	}
}

// ---------------------------------------------------------------------------
// struct / map declarations
// ---------------------------------------------------------------------------

func TestTopicAndGroupJSONTags(t *testing.T) {
	tp := Topic{Name: "n", ID: "i"}
	b, err := json.Marshal(tp)
	if err != nil {
		t.Fatalf("marshal topic: %v", err)
	}
	if !strings.Contains(string(b), `"topic_name":"n"`) || !strings.Contains(string(b), `"topic_id":"i"`) {
		t.Fatalf("unexpected topic json: %s", string(b))
	}
	g := Group{Name: "gn", ID: "gi"}
	b, _ = json.Marshal(g)
	if !strings.Contains(string(b), `"group_name":"gn"`) {
		t.Fatalf("unexpected group json: %s", string(b))
	}
}

func TestRedisKeyFormats(t *testing.T) {
	cases := []struct {
		format string
		got    string
		want   string
	}{
		{DeviceTopic, fmt.Sprintf(DeviceTopic, "d1"), "d:d1:topic"},
		{DeviceGroup, fmt.Sprintf(DeviceGroup, "d1"), "d:d1:group"},
		{DeviceOnLine, fmt.Sprintf(DeviceOnLine, "d1"), "d:d1:onlien"},
		{TopicKey, fmt.Sprintf(TopicKey, "t1"), "topic:t1"},
		{TopicAllDevice, fmt.Sprintf(TopicAllDevice, "t1"), "topic:t1:all"},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Fatalf("key format: want %q got %q", tc.want, tc.got)
		}
	}
}

// sanity: the ws client IP setter used by handlers
func TestWsClientAddConn(t *testing.T) {
	ws := NewWsClient()
	if ws.AddConn(nil) != ws {
		t.Fatal("AddConn must return the receiver")
	}
}
