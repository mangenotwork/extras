package engine

// Engine level tests for the Push service. The TCP and UDP servers are started
// on ephemeral loopback ports (conf.Arg.TcpServer/UdpServer.Prod are temporarily
// replaced) and driven with real net connections. Redis access goes to the
// in-process fake RESP server. MongoDB/MQ/SMTP style external dependencies are
// not started.

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"testing"
	"time"

	"github.com/mangenotwork/extras/apps/Push/model"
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
	conf.Arg.Redis = &conf.Redis{Host: host, Port: port, DB: 0, MaxIdle: 10, MaxActive: 100}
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
	model.UDPListener = nil
}

func freeTCPPort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatalf("free port: %v", err)
	}
	defer l.Close()
	_, p, err := net.SplitHostPort(l.Addr().String())
	if err != nil {
		t.Fatalf("split: %v", err)
	}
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

func waitDial(t *testing.T, addr string) net.Conn {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		c, err := net.Dial("tcp", addr)
		if err == nil {
			return c
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("tcp server not reachable on %s", addr)
	return nil
}

func readCmdFrame(t *testing.T, c net.Conn) model.CmdData {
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
// engine/mq.go message handlers
// ---------------------------------------------------------------------------

func TestSendMessageInvalidJSON(t *testing.T) {
	resetRuntime()
	sendMessage([]byte("not json")) // must only log, never panic
}

func TestSendMessageFanout(t *testing.T) {
	resetRuntime()
	got := make(chan model.CmdData, 1)
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	go func() {
		buf := make([]byte, 4096)
		_ = b.SetReadDeadline(time.Now().Add(3 * time.Second))
		n, err := b.Read(buf)
		if err != nil {
			got <- model.CmdData{Cmd: "err"}
			return
		}
		var c model.CmdData
		_ = json.Unmarshal(buf[:n], &c)
		got <- c
	}()

	model.TopicMap["t-eng"] = &model.Topic{
		Name:      "t-eng",
		TcpClient: map[string]*model.TcpClient{"dev": {Conn: a}},
	}
	msg := mq.MQMsg{Topic: "t-eng", Message: "hi"}
	data, _ := json.Marshal(msg)
	sendMessage(data)

	select {
	case c := <-got:
		if c.Cmd != "TopicMessage" {
			t.Fatalf("frame: %+v", c)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timeout waiting for fanout frame")
	}
}

func TestSendMessageUnknownTopic(t *testing.T) {
	resetRuntime()
	msg := mq.MQMsg{Topic: "unknown", Message: "x"}
	data, _ := json.Marshal(msg)
	sendMessage(data) // topic absent from TopicMap: no-op
}

func TestDeviceDoInvalidJSON(t *testing.T) {
	resetRuntime()
	deviceDo([]byte("{")) // must only log
}

func TestDeviceDoDisconnection(t *testing.T) {
	resetRuntime()
	model.TopicMap["t-disc"] = &model.Topic{
		Name:      "t-disc",
		TcpClient: map[string]*model.TcpClient{"d1": {}},
	}
	model.TopicDisconnection("t-disc")
	if len(model.TopicMap["t-disc"].TcpClient) != 0 {
		t.Fatal("topic connections not cleared")
	}
}

func TestDeviceDoAddAndDel(t *testing.T) {
	resetRuntime()
	fakeRedis.store.exec([]string{"HMSET", "topic:t-dev", "name", "t-dev"})
	model.TopicMap["t-dev"] = &model.Topic{
		Name:      "t-dev",
		WsClient:  map[string]*model.WsClient{},
		TcpClient: map[string]*model.TcpClient{},
		UdpClient: map[string]*model.UdpClient{},
	}
	conn := model.NewTcpClient()
	conn.IntoAllClient("dev-eng")

	add := mq.MQDevice{Type: "add", Topic: "t-dev", Device: "dev-eng"}
	b, _ := json.Marshal(add)
	deviceDo(b)
	if _, ok := model.TopicMap["t-dev"].TcpClient["dev-eng"]; !ok {
		t.Fatal("mq add did not register the connection")
	}

	del := mq.MQDevice{Type: "del", Topic: "t-dev", Device: "dev-eng"}
	b, _ = json.Marshal(del)
	deviceDo(b)
	if _, ok := model.TopicMap["t-dev"].TcpClient["dev-eng"]; ok {
		t.Fatal("mq del did not unregister the connection")
	}

	// unknown type: no-op
	deviceDo([]byte(`{"Type":"nope","Topic":"t-dev","Device":"dev-eng"}`))
}

// ---------------------------------------------------------------------------
// engine/tcp.go
// ---------------------------------------------------------------------------

func TestStartTcpServerInvalidAndAuth(t *testing.T) {
	resetRuntime()
	port := freeTCPPort(t)
	conf.Arg.TcpServer = &conf.TcpServer{Open: true, Prod: port}
	StartTcpServer()

	conn := waitDial(t, "127.0.0.1:"+port)
	defer conn.Close()

	// invalid json => protocol error frame
	if _, err := conn.Write([]byte("not-json")); err != nil {
		t.Fatalf("write: %v", err)
	}
	frame := readCmdFrame(t, conn)
	if frame.Cmd != "Message" {
		t.Fatalf("invalid json reply cmd: %+v", frame)
	}
	if msg, _ := frame.Data.(string); msg != "非法数据格式" {
		t.Fatalf("invalid json reply: %+v", frame)
	}

	// Auth => device registered, welcome message
	auth := &model.CmdData{Cmd: "Auth", Data: map[string]interface{}{"device": "dev-tcp-eng"}}
	if _, err := conn.Write(auth.Byte()); err != nil {
		t.Fatalf("write auth: %v", err)
	}
	frame = readCmdFrame(t, conn)
	if msg, _ := frame.Data.(string); msg != "连接成功" {
		t.Fatalf("auth reply: %+v", frame)
	}
	if _, ok := model.AllTcpClient["dev-tcp-eng"]; !ok {
		t.Fatal("tcp device not registered after Auth")
	}

	// unknown command
	unknown := &model.CmdData{Cmd: "Nope"}
	if _, err := conn.Write(unknown.Byte()); err != nil {
		t.Fatalf("write unknown: %v", err)
	}
	frame = readCmdFrame(t, conn)
	if msg, _ := frame.Data.(string); msg != "未知Cmd" {
		t.Fatalf("unknown cmd reply: %+v", frame)
	}
}

// ---------------------------------------------------------------------------
// engine/udp.go
// ---------------------------------------------------------------------------

func TestUDPSendNilListener(t *testing.T) {
	resetRuntime()
	// UDPListener nil => UDPSend returns without touching anything.
	UDPSend(&net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 1}, []byte("x"))
}

func TestStartUdpServer(t *testing.T) {
	resetRuntime()
	port := freeUDPPort(t)
	conf.Arg.UdpServer = &conf.UdpServer{Open: true, Prod: port}

	client, err := net.Dial("udp", "127.0.0.1:"+port)
	if err != nil {
		t.Fatalf("dial udp: %v", err)
	}
	defer client.Close()
	StartUdpServer()

	// wait until the listener is installed
	deadline := time.Now().Add(3 * time.Second)
	for model.UDPListener == nil && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if model.UDPListener == nil {
		t.Fatal("udp listener never started")
	}

	// invalid json => 非法数据格式
	if _, err := client.Write([]byte("garbage")); err != nil {
		t.Fatalf("write: %v", err)
	}
	buf := make([]byte, 4096)
	_ = client.SetReadDeadline(time.Now().Add(3 * time.Second))
	n, err := client.Read(buf)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(buf[:n]) != `{"cmd":"Message","data":"非法数据格式"}` {
		t.Fatalf("udp invalid json reply: %q", string(buf[:n]))
	}

	// Auth => 连接成功
	auth := &model.CmdData{Cmd: "Auth", Data: map[string]interface{}{"device": "dev-udp-eng"}}
	if _, err := client.Write(auth.Byte()); err != nil {
		t.Fatalf("write auth: %v", err)
	}
	_ = client.SetReadDeadline(time.Now().Add(3 * time.Second))
	n, err = client.Read(buf)
	if err != nil {
		t.Fatalf("read auth: %v", err)
	}
	var frame model.CmdData
	if err := json.Unmarshal(buf[:n], &frame); err != nil {
		t.Fatalf("invalid frame %q: %v", string(buf[:n]), err)
	}
	if msg, _ := frame.Data.(string); msg != "连接成功" {
		t.Fatalf("udp auth reply: %+v", frame)
	}
	if _, ok := model.AllUdpClient["dev-udp-eng"]; !ok {
		t.Fatal("udp device not registered after Auth")
	}
}

// ---------------------------------------------------------------------------
// engine/job.go + engine/mq.go startup stubs
// ---------------------------------------------------------------------------

func TestStartJobServerInitialisesTopicMap(t *testing.T) {
	model.TopicMap = nil
	StartJobServer()
	deadline := time.Now().Add(2 * time.Second)
	for model.TopicMap == nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if model.TopicMap == nil {
		t.Fatal("StartJobServer did not initialise model.TopicMap")
	}
}

func TestStartMqServerWithoutBroker(t *testing.T) {
	// Both consumers target an empty nsq lookupd address => they log and return.
	StartMqServer()
	time.Sleep(50 * time.Millisecond)
}

// StartHttp binds a fixed port from conf and has no shutdown handle, so it is
// intentionally not started here: the same handler wiring is covered by the
// httptest based tests in the handler package.
