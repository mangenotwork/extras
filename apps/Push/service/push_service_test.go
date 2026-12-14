package service

// Unit tests for the Push service layer. Redis backed paths run against the
// in-process fake RESP server (fake_redis_test.go); mq/mongo backed paths that
// require real external services are exercised only up to their error/no-op
// branches and are documented in the report.

import (
	"fmt"
	"os"
	"testing"

	"github.com/mangenotwork/extras/apps/Push/model"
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
	conf.Arg.Redis = &conf.Redis{Host: host, Port: port, DB: 0, MaxIdle: 10, MaxActive: 100}
	// mq is configured but unreachable: Producer("") returns before dialing,
	// which is the only mq branch these tests need.
	conf.Arg.MqType = "nsq"
	conf.Arg.Nsq = &conf.Nsq{Producer: "", Consumer: ""}
	code := m.Run()
	s.Close()
	os.Exit(code)
}

func resetRuntime() {
	fakeRedis.store.reset()
	model.TopicMap = make(map[string]*model.Topic)
	model.GroupMap = make(map[string]*model.Group)
	model.AllWsClient = make(map[string]*model.WsClient)
	model.AllTcpClient = make(map[string]*model.TcpClient)
	model.AllUdpClient = make(map[string]*model.UdpClient)
}

type fakeClient struct {
	ws  *model.WsClient
	tcp *model.TcpClient
	udp *model.UdpClient

	who  string
	msgs []string
	into string
}

func (c *fakeClient) SendMessage(str string)      { c.msgs = append(c.msgs, str) }
func (c *fakeClient) IntoAllClient(device string) { c.into = device }
func (c *fakeClient) GetWsConn() *model.WsClient  { return c.ws }
func (c *fakeClient) GetTcpConn() *model.TcpClient {
	return c.tcp
}
func (c *fakeClient) GetUdpConn() *model.UdpClient { return c.udp }
func (c *fakeClient) Who() string                  { return c.who }

func (c *fakeClient) lastMsg() string {
	if len(c.msgs) == 0 {
		return ""
	}
	return c.msgs[len(c.msgs)-1]
}

// ---------------------------------------------------------------------------
// topic.go
// ---------------------------------------------------------------------------

func TestNewTopicAndTopicIsHave(t *testing.T) {
	resetRuntime()
	if TopicIsHave("t1") {
		t.Fatal("topic must not exist yet")
	}
	if err := NewTopic("t1"); err != nil {
		t.Fatalf("NewTopic: %v", err)
	}
	if !TopicIsHave("t1") {
		t.Fatal("topic should exist after NewTopic")
	}
	tp, ok := model.TopicMap["t1"]
	if !ok {
		t.Fatal("topic not registered in model.TopicMap")
	}
	if tp.Name != "t1" || tp.ID != "t1" {
		t.Fatalf("topic identity mismatch: %+v", tp)
	}
	if tp.WsClient == nil || tp.TcpClient == nil || tp.UdpClient == nil {
		t.Fatal("topic client maps must be initialised")
	}
}

func TestNewTopicDuplicate(t *testing.T) {
	resetRuntime()
	if err := NewTopic("dup"); err != nil {
		t.Fatalf("first NewTopic: %v", err)
	}
	if err := NewTopic("dup"); err == nil {
		t.Fatal("expected duplicate topic error")
	}
}

func TestNewTopicEmptyName(t *testing.T) {
	resetRuntime()
	// no validation on the name today: the empty name is accepted as a topic.
	if err := NewTopic(""); err != nil {
		t.Fatalf("NewTopic(\"\"): %v", err)
	}
	if !TopicIsHave("") {
		t.Fatal("empty named topic should exist")
	}
}

func TestTopicSendMissingTopic(t *testing.T) {
	resetRuntime()
	if err := TopicSend("no-such", "payload"); err == nil {
		t.Fatal("expected topic missing error")
	}
}

func TestTopicAddDelAndDisconnectionDevice(t *testing.T) {
	resetRuntime()
	// mq producer address is empty => Producer logs and returns, no dial.
	if err := TopicAddDevice("t1", "d1"); err != nil {
		t.Fatalf("TopicAddDevice: %v", err)
	}
	if err := TopicDelDevice("t1", "d1"); err != nil {
		t.Fatalf("TopicDelDevice: %v", err)
	}
	if err := TopicDisconnectionDevice("t1"); err != nil {
		t.Fatalf("TopicDisconnectionDevice: %v", err)
	}
}

// ---------------------------------------------------------------------------
// into.go
// ---------------------------------------------------------------------------

func TestIntoNewDevice(t *testing.T) {
	resetRuntime()
	model.TopicMap = map[string]*model.Topic{}
	fakeRedis.store.addSet("d:dev-new:topic", "tp-x")
	fakeRedis.store.exec([]string{"HMSET", "topic:tp-x", "name", "tp-x"})

	client := &fakeClient{who: "tcp", tcp: model.NewTcpClient(), ws: model.NewWsClient()}
	device := Into(client, "dev-new")
	if device == nil {
		t.Fatal("Into returned nil device")
	}
	if device.ID != "dev-new" {
		t.Fatalf("device id: want dev-new got %q", device.ID)
	}
	if client.into != "dev-new" {
		t.Fatalf("IntoAllClient not called: %q", client.into)
	}
	if client.lastMsg() != "连接成功" {
		t.Fatalf("last message: want 连接成功 got %q", client.lastMsg())
	}
	if !device.OnLineState() {
		t.Fatal("device should be online after Into")
	}
	tp, ok := model.TopicMap["tp-x"]
	if !ok {
		t.Fatal("subscribed topic not restored on connect")
	}
	if _, ok := tp.TcpClient["dev-new"]; !ok {
		t.Fatal("tcp connection not registered on restored topic")
	}
}

func TestIntoAlreadyOnlineDevice(t *testing.T) {
	resetRuntime()
	client := &fakeClient{who: "tcp", tcp: model.NewTcpClient()}
	pre := model.Device{ID: "dev-on"}
	pre.UpLine()

	device := Into(client, "dev-on")
	// Into returns the named device value even on the early-return path.
	if device == nil || device.ID != "dev-on" {
		t.Fatalf("expected the device value back, got %+v", device)
	}
	if client.lastMsg() != "设备已经在线" {
		t.Fatalf("last message: want 设备已经在线 got %q", client.lastMsg())
	}
	if client.into != "" {
		t.Fatal("IntoAllClient must not be called when device is online")
	}
}

func TestIntoAlreadyOnlineUdpDevice(t *testing.T) {
	resetRuntime()
	pre := model.Device{ID: "dev-udp"}
	pre.UpLine()

	client := &fakeClient{who: "udp", udp: model.NewUdpClient()}
	device := Into(client, "dev-udp")
	if device == nil {
		t.Fatal("udp devices bypass the online check and must be re-registered")
	}
	if client.lastMsg() != "连接成功" {
		t.Fatalf("last message: want 连接成功 got %q", client.lastMsg())
	}
}

// ---------------------------------------------------------------------------
// Interactive command dispatch
// ---------------------------------------------------------------------------

func TestInteractiveUnknownCmd(t *testing.T) {
	resetRuntime()
	client := &fakeClient{who: "tcp", tcp: model.NewTcpClient()}
	device := Interactive(&model.CmdData{Cmd: "Nope"}, client)
	if device != nil {
		t.Fatalf("expected nil device, got %+v", device)
	}
	if client.lastMsg() != "未知Cmd" {
		t.Fatalf("want 未知Cmd, got %q", client.lastMsg())
	}
}

func TestInteractiveAuth(t *testing.T) {
	resetRuntime()
	client := &fakeClient{who: "tcp", tcp: model.NewTcpClient()}
	device := Interactive(&model.CmdData{
		Cmd:  "Auth",
		Data: map[string]interface{}{"device": "dev-auth"},
	}, client)
	if device == nil || device.ID != "dev-auth" {
		t.Fatalf("Auth did not create device: %+v", device)
	}
	if client.lastMsg() != "连接成功" {
		t.Fatalf("want 连接成功, got %q", client.lastMsg())
	}
}

func TestInteractiveAuthMissingOrInvalidDevice(t *testing.T) {
	cases := []struct {
		name string
		data interface{}
	}{
		{"no device key", map[string]interface{}{"other": "x"}},
		{"device not a string", map[string]interface{}{"device": 123}},
		{"empty device", map[string]interface{}{"device": ""}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resetRuntime()
			client := &fakeClient{who: "tcp", tcp: model.NewTcpClient()}
			device := Interactive(&model.CmdData{Cmd: "Auth", Data: tc.data}, client)
			if device != nil {
				t.Fatalf("expected nil device, got %+v", device)
			}
			if len(client.msgs) != 0 {
				t.Fatalf("expected no reply, got %v", client.msgs)
			}
		})
	}
}

func TestInteractiveAuthNonMapDataPanics(t *testing.T) {
	// Characterization test: Interactive does an unchecked type assertion
	// data.Data.(map[string]interface{}) for the Auth/TopicJoin/TopicCancel
	// commands, so any non-object payload panics the connection handler.
	// Reported as suspicious logic; not fixed.
	resetRuntime()
	client := &fakeClient{who: "tcp", tcp: model.NewTcpClient()}
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic for non-map Auth payload")
		}
	}()
	Interactive(&model.CmdData{Cmd: "Auth", Data: "not-a-map"}, client)
}

func TestInteractiveGroupCommandsAreNoOps(t *testing.T) {
	resetRuntime()
	for _, cmd := range []string{"GroupJoin", "GroupQuit"} {
		client := &fakeClient{who: "tcp", tcp: model.NewTcpClient()}
		if device := Interactive(&model.CmdData{Cmd: cmd}, client); device != nil {
			t.Fatalf("%s: expected nil device", cmd)
		}
		if len(client.msgs) != 0 {
			t.Fatalf("%s: expected no reply, got %v", cmd, client.msgs)
		}
	}
}

// TopicJoin/TopicCancel are not covered: Interactive passes the (always nil) named
// return value `device` to (*Device).SubTopic/ CancelTopic, so they nil-panic on
// the first redis call. This is documented in the report instead of pinned here.
