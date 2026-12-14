package handler

// HTTP/WebSocket handler tests for the Push service. Only the branches that do
// not need MongoDB are covered; redis backed branches use the in-process fake
// RESP server (fake_redis_test.go). MongoDB backed handlers are documented in
// the report as skipped.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/mangenotwork/extras/apps/Push/model"
	"github.com/mangenotwork/extras/common/conf"
	"github.com/mangenotwork/extras/common/httpser"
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
}

func decodeBody(t *testing.T, body []byte) httpser.HttpOutBody {
	t.Helper()
	var out httpser.HttpOutBody
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("invalid json body: %v (%s)", err, string(body))
	}
	return out
}

func newReq(method, target string, body []byte) *http.Request {
	var r *http.Request
	if body == nil {
		r = httptest.NewRequest(method, target, nil)
	} else {
		r = httptest.NewRequest(method, target, bytes.NewReader(body))
	}
	return r
}

// ---------------------------------------------------------------------------
// simple handlers
// ---------------------------------------------------------------------------

func TestHello(t *testing.T) {
	w := httptest.NewRecorder()
	Hello(w, newReq(http.MethodGet, "/", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status: want 200 got %d", w.Code)
	}
	if body := w.Body.String(); body != "Hello ManGe" {
		t.Fatalf("body: %q", body)
	}
}

func TestGetDeviceId(t *testing.T) {
	w := httptest.NewRecorder()
	GetDeviceId(w, newReq(http.MethodPost, "/register", nil))
	body := decodeBody(t, w.Body.Bytes())
	if body.Code != 0 {
		t.Fatalf("code: want 0 got %d", body.Code)
	}
	id, ok := body.Data.(string)
	if !ok || len(id) != 36 || strings.Count(id, "-") != 4 {
		t.Fatalf("expected a uuid string, got %v", body.Data)
	}
	// two calls must return different ids
	w2 := httptest.NewRecorder()
	GetDeviceId(w2, newReq(http.MethodPost, "/register", nil))
	if decodeBody(t, w2.Body.Bytes()).Data == body.Data {
		t.Fatal("device ids must be unique")
	}
}

// ---------------------------------------------------------------------------
// topic create / publish
// ---------------------------------------------------------------------------

func TestTopicCreate(t *testing.T) {
	resetRuntime()
	w := httptest.NewRecorder()
	body := []byte(`{"topic_name":"t-create"}`)
	TopicCreate(w, newReq(http.MethodPost, "/topic/create", body))
	out := decodeBody(t, w.Body.Bytes())
	if out.Code != 0 {
		t.Fatalf("code: want 0 got %d (%+v)", out.Code, out)
	}
	if !strings.Contains(w.Body.String(), "succeed") {
		t.Fatalf("unexpected body: %s", w.Body.String())
	}
	// The json body is decoded into the request struct, so the named topic exists.
	tp, ok := model.TopicMap["t-create"]
	if !ok {
		t.Fatal("topic t-create should have been created")
	}
	if tp.Name != "t-create" || tp.WsClient == nil || tp.TcpClient == nil || tp.UdpClient == nil {
		t.Fatalf("unexpected topic: %+v", tp)
	}
	if !fakeRedis.store.exists("topic:t-create") {
		t.Fatal("topic key missing in redis")
	}
}

func TestTopicCreateDuplicate(t *testing.T) {
	resetRuntime()
	fakeRedis.store.exec([]string{"HMSET", "topic:dup-topic", "name", "dup-topic"})
	w := httptest.NewRecorder()
	TopicCreate(w, newReq(http.MethodPost, "/topic/create", []byte(`{"topic_name":"dup-topic"}`)))
	out := decodeBody(t, w.Body.Bytes())
	if out.Code != 2001 {
		t.Fatalf("code: want 2001 got %d (%+v)", out.Code, out)
	}
}

func TestPublishMissingTopic(t *testing.T) {
	resetRuntime()
	w := httptest.NewRecorder()
	Publish(w, newReq(http.MethodPost, "/topic/publish", []byte(`{"topic_name":"nope","data":"x"}`)))
	out := decodeBody(t, w.Body.Bytes())
	if out.Code != 2001 {
		t.Fatalf("code: want 2001 got %d (%+v)", out.Code, out)
	}
	if !strings.Contains(out.Msg, "topic") {
		t.Fatalf("unexpected error message: %q", out.Msg)
	}
}

// ---------------------------------------------------------------------------
// subscription / cancel
// ---------------------------------------------------------------------------

func TestSubscriptionMissingTopic(t *testing.T) {
	resetRuntime()
	w := httptest.NewRecorder()
	Subscription(w, newReq(http.MethodPost, "/topic/sub", []byte(`{"topic_name":"nope","device_list":["d1"]}`)))
	out := decodeBody(t, w.Body.Bytes())
	if out.Code != 2001 {
		t.Fatalf("code: want 2001 got %d (%+v)", out.Code, out)
	}
}

func TestSubscriptionSuccess(t *testing.T) {
	resetRuntime()
	fakeRedis.store.exec([]string{"HMSET", "topic:t-sub", "name", "t-sub"})
	model.TopicMap["t-sub"] = &model.Topic{
		Name:      "t-sub",
		ID:        "t-sub",
		WsClient:  make(map[string]*model.WsClient),
		TcpClient: make(map[string]*model.TcpClient),
		UdpClient: make(map[string]*model.UdpClient),
	}

	// Register a live ws client so the handler takes the in-memory path.
	ws := model.NewWsClient().SetIP("127.0.0.1")
	ws.IntoAllClient("dev-live")

	w := httptest.NewRecorder()
	Subscription(w, newReq(http.MethodPost, "/topic/sub",
		[]byte(`{"topic_name":"t-sub","device_list":["dev-live"]}`)))
	out := decodeBody(t, w.Body.Bytes())
	if out.Code != 0 {
		t.Fatalf("code: want 0 got %d (%+v)", out.Code, out)
	}
	if _, ok := model.TopicMap["t-sub"].WsClient["dev-live"]; !ok {
		t.Fatal("live device ws connection not registered on the topic")
	}
	if got := model.GetTopicAllDevice("t-sub"); len(got) != 1 || got[0] != "dev-live" {
		t.Fatalf("topic/all device set: %v", got)
	}
}

func TestSubscriptionOfflineDevice(t *testing.T) {
	// Device without a local connection: the handler publishes an mq add message
	// (a no-op with an empty producer addr) and still records the subscription.
	resetRuntime()
	fakeRedis.store.exec([]string{"HMSET", "topic:t-off", "name", "t-off"})
	w := httptest.NewRecorder()
	Subscription(w, newReq(http.MethodPost, "/topic/sub",
		[]byte(`{"topic_name":"t-off","device_list":["dev-off"]}`)))
	out := decodeBody(t, w.Body.Bytes())
	if out.Code != 0 {
		t.Fatalf("code: want 0 got %d (%+v)", out.Code, out)
	}
	if got := model.GetTopicAllDevice("t-off"); len(got) != 1 || got[0] != "dev-off" {
		t.Fatalf("topic/all device set: %v", got)
	}
}

func TestSubscriptionDirectDevice(t *testing.T) {
	// Exercises the same in-memory path as Subscription, but through the model
	// layer where the device list is explicit.
	resetRuntime()
	fakeRedis.store.exec([]string{"HMSET", "topic:sub-dir", "name", "sub-dir"})
	d := &model.Device{ID: "dev-direct"}
	conn := model.NewTcpClient()
	if err := d.SubTopic(conn, "sub-dir"); err != nil {
		t.Fatalf("SubTopic: %v", err)
	}
	if model.GetTopicAllDevice("sub-dir") == nil {
		t.Fatal("subscription not recorded")
	}
}

func TestTopicCancel(t *testing.T) {
	resetRuntime()
	w := httptest.NewRecorder()
	TopicCancel(w, newReq(http.MethodPost, "/topic/cancel", []byte(`{"topic_name":"t-cancel","device_list":["d1"]}`)))
	out := decodeBody(t, w.Body.Bytes())
	if out.Code != 2001 {
		t.Fatalf("missing topic: want 2001 got %d", out.Code)
	}

	fakeRedis.store.exec([]string{"HMSET", "topic:t-cancel", "name", "t-cancel"})
	w2 := httptest.NewRecorder()
	TopicCancel(w2, newReq(http.MethodPost, "/topic/cancel", []byte(`{"topic_name":"t-cancel","device_list":["d1"]}`)))
	out2 := decodeBody(t, w2.Body.Bytes())
	if out2.Code != 0 {
		t.Fatalf("existing topic: want 0 got %d (%+v)", out2.Code, out2)
	}
}

// ---------------------------------------------------------------------------
// read only handlers (redis backed)
// ---------------------------------------------------------------------------

func TestDeviceViewTopic(t *testing.T) {
	resetRuntime()
	fakeRedis.store.addSet("d:dev-view:topic", "t-a", "t-b")
	w := httptest.NewRecorder()
	DeviceViewTopic(w, newReq(http.MethodGet, "/device/view/topic?device=dev-view", nil))
	out := decodeBody(t, w.Body.Bytes())
	if out.Code != 0 {
		t.Fatalf("code: want 0 got %d (%+v)", out.Code, out)
	}
	list, ok := out.Data.([]interface{})
	if !ok {
		t.Fatalf("data type: %T", out.Data)
	}
	if len(list) != 2 {
		t.Fatalf("want 2 topics, got %v", list)
	}
}

func TestTopicAllDevice(t *testing.T) {
	resetRuntime()
	fakeRedis.store.addSet("topic:t-all:all", "dev-1", "dev-2")
	w := httptest.NewRecorder()
	TopicAllDevice(w, newReq(http.MethodGet, "/topic/all/device?topic=t-all", nil))
	out := decodeBody(t, w.Body.Bytes())
	if out.Code != 0 {
		t.Fatalf("code: want 0 got %d", out.Code)
	}
	list, ok := out.Data.([]interface{})
	if !ok || len(list) != 2 {
		t.Fatalf("want 2 devices, got %v", out.Data)
	}
}

func TestTopicCheckDevice(t *testing.T) {
	has := []struct {
		name  string
		topic string
		dev   string
		want  string
	}{
		{"member", "t-check", "dev-ok", "dev-ok订阅了t-check"},
		{"non member", "t-check", "dev-no", "dev-no没有订阅t-check"},
	}
	resetRuntime()
	fakeRedis.store.addSet("topic:t-check:all", "dev-ok")
	for _, tc := range has {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			TopicCheckDevice(w, newReq(http.MethodGet, "/topic/check/device?topic="+tc.topic+"&device="+tc.dev, nil))
			out := decodeBody(t, w.Body.Bytes())
			if out.Code != 0 {
				t.Fatalf("code: want 0 got %d", out.Code)
			}
			if out.Data != tc.want {
				t.Fatalf("data: want %q got %v", tc.want, out.Data)
			}
		})
	}
}

func TestTopicDisconnectionHandler(t *testing.T) {
	resetRuntime()
	w := httptest.NewRecorder()
	TopicDisconnection(w, newReq(http.MethodGet, "/topic/disconnection/all?topic=t", nil))
	out := decodeBody(t, w.Body.Bytes())
	if out.Code != 0 {
		t.Fatalf("code: want 0 got %d (%+v)", out.Code, out)
	}
}

// ---------------------------------------------------------------------------
// websocket handler
// ---------------------------------------------------------------------------

type wsFrame struct {
	Cmd  string      `json:"cmd"`
	Data interface{} `json:"data"`
}

func readWSFrame(t *testing.T, c *websocket.Conn) wsFrame {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, data, err := c.ReadMessage()
	if err != nil {
		t.Fatalf("read ws message: %v", err)
	}
	var f wsFrame
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatalf("invalid ws json: %v (%s)", err, string(data))
	}
	return f
}

func wsURL(srv *httptest.Server, query string) string {
	return "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws" + query
}

func TestWsHandlerWelcomeWithDevice(t *testing.T) {
	resetRuntime()
	srv := httptest.NewServer(http.HandlerFunc(Ws))
	defer srv.Close()

	c, _, err := websocket.DefaultDialer.Dial(wsURL(srv, "?device=dev-ws"), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()

	f := readWSFrame(t, c)
	if f.Cmd != "Message" || f.Data != "连接成功" {
		t.Fatalf("welcome frame: %+v", f)
	}
	if _, ok := model.AllWsClient["dev-ws"]; !ok {
		t.Fatal("device connection not registered")
	}
}

func TestWsHandlerRequiresAuthMessage(t *testing.T) {
	resetRuntime()
	srv := httptest.NewServer(http.HandlerFunc(Ws))
	defer srv.Close()

	// no device query parameter => prompt asking the client to send Auth
	c, _, err := websocket.DefaultDialer.Dial(wsURL(srv, ""), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	f := readWSFrame(t, c)
	msg, _ := f.Data.(string)
	if !strings.Contains(msg, "未知身份连接") {
		t.Fatalf("expected unknown identity prompt, got %+v", f)
	}

	// sending an Auth frame registers the device and answers 连接成功
	auth := &model.CmdData{Cmd: "Auth", Data: map[string]interface{}{"device": "dev-late"}}
	if err := c.WriteMessage(websocket.BinaryMessage, auth.Byte()); err != nil {
		t.Fatalf("write auth: %v", err)
	}
	f2 := readWSFrame(t, c)
	if f2.Cmd != "Message" || f2.Data != "连接成功" {
		t.Fatalf("auth frame: %+v", f2)
	}
	if _, ok := model.AllWsClient["dev-late"]; !ok {
		t.Fatal("device not registered after Auth frame")
	}
}

func TestWsHandlerInvalidJSON(t *testing.T) {
	resetRuntime()
	srv := httptest.NewServer(http.HandlerFunc(Ws))
	defer srv.Close()
	c, _, err := websocket.DefaultDialer.Dial(wsURL(srv, "?device=dev-bad"), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	// consume the welcome frame first
	_ = readWSFrame(t, c)
	if err := c.WriteMessage(websocket.BinaryMessage, []byte("not json")); err != nil {
		t.Fatalf("write: %v", err)
	}
	f := readWSFrame(t, c)
	if f.Cmd != "Message" || f.Data != "非法数据格式" {
		t.Fatalf("invalid json frame: %+v", f)
	}
}

// TopicLog/Publish success paths need MongoDB and are skipped, see report.
