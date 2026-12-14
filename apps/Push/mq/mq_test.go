package mq

// Unit tests for the mq abstraction. NSQ/RabbitMQ are external services that
// are unreachable in this environment, so only the factory, parameter validation
// and fail-fast error branches are asserted; no message is ever published.

import (
	"encoding/json"
	"testing"
	"time"

	gnsq "github.com/nsqio/go-nsq"
	"github.com/mangenotwork/extras/common/conf"
)

func setupConf() {
	conf.Arg.Nsq = &conf.Nsq{Producer: "", Consumer: ""}
	conf.Arg.Rabbit = &conf.Rabbit{Addr: "127.0.0.1:1", User: "u", Password: "p"}
}

func TestNewMQ(t *testing.T) {
	setupConf()
	cases := []struct {
		mqType  string
		wantNsq bool
	}{
		{"nsq", true},
		{"", true},          // default branch
		{"kafka", true},     // unknown types fall back to nsq
		{"rabbit", false},
	}
	for _, tc := range cases {
		conf.Arg.MqType = tc.mqType
		m := NewMQ()
		if m == nil {
			t.Fatalf("type %q: NewMQ returned nil", tc.mqType)
		}
		_, isNsq := m.(*MQNsqService)
		if isNsq != tc.wantNsq {
			t.Fatalf("type %q: want nsq=%v got %T", tc.mqType, tc.wantNsq, m)
		}
	}
}

func TestNsqNewProducerRequiresAddr(t *testing.T) {
	setupConf()
	m := &MQNsqService{}
	p, err := m.newProducer("")
	if err == nil {
		t.Fatal("expected error for empty nsq addr")
	}
	if p != nil {
		t.Fatalf("expected nil producer, got %+v", p)
	}
}

func TestNsqProducerWithoutAddrIsNoOp(t *testing.T) {
	setupConf()
	// Producer address is empty: Producer logs and returns before dialing.
	(&MQNsqService{}).Producer("t", []byte("1"))
}

func TestNsqConsumerWithoutAddrIsNoOp(t *testing.T) {
	setupConf()
	// Consumer address is empty: newMessageHandler fails, Consumer returns.
	(&MQNsqService{}).Consumer("t", make(chan []byte, 1), func(b []byte) {})
}

func TestNewMessageHandler(t *testing.T) {
	if _, err := newMessageHandler("", "ch"); err == nil {
		t.Fatal("expected error for empty server")
	}
	// A non-empty address only builds the struct, it does not connect.
	mh, err := newMessageHandler("127.0.0.1:4150", "channel-1")
	if err != nil {
		t.Fatalf("newMessageHandler: %v", err)
	}
	if mh == nil {
		t.Fatal("nil message handler")
	}
	if mh.Channel != "channel-1" || mh.nsqServer != "127.0.0.1:4150" {
		t.Fatalf("handler fields: %+v", mh)
	}
	if mh.msgChan == nil || cap(mh.msgChan) != 1024 {
		t.Fatalf("msgChan capacity: %d", cap(mh.msgChan))
	}
	if mh.stop {
		t.Fatal("stop must default to false")
	}
}

func TestSetMaxInFlight(t *testing.T) {
	setupConf()
	mh, err := newMessageHandler("127.0.0.1:4150", "ch")
	if err != nil {
		t.Fatalf("newMessageHandler: %v", err)
	}
	mh.setMaxInFlight(1000)
	if mh.maxInFlight != 1000 {
		t.Fatalf("maxInFlight: want 1000 got %d", mh.maxInFlight)
	}
}

func TestHandlerMessage(t *testing.T) {
	mh, err := newMessageHandler("127.0.0.1:4150", "ch")
	if err != nil {
		t.Fatalf("newMessageHandler: %v", err)
	}

	msg := &gnsq.Message{Body: []byte("hello")}
	if err := mh.handlerMessage(msg); err != nil {
		t.Fatalf("handlerMessage: %v", err)
	}
	select {
	case got := <-mh.msgChan:
		if string(got.Body) != "hello" {
			t.Fatalf("body: want hello got %q", string(got.Body))
		}
	case <-time.After(time.Second):
		t.Fatal("handlerMessage did not enqueue the message")
	}

	// stop=true: message must be dropped
	mh.stop = true
	if err := mh.handlerMessage(&gnsq.Message{Body: []byte("dropped")}); err != nil {
		t.Fatalf("handlerMessage with stop: %v", err)
	}
	select {
	case got := <-mh.msgChan:
		t.Fatalf("stopped handler must not enqueue, got %q", string(got.Body))
	case <-time.After(100 * time.Millisecond):
	}
}

func TestRabbitProducerURL(t *testing.T) {
	setupConf()
	conf.Arg.Rabbit = &conf.Rabbit{Addr: "127.0.0.1:1", User: "user", Password: "pass"}
	m := &MQRabbitService{}
	url := m.newProducer()
	want := "amqp://user:pass@127.0.0.1:1"
	if url != want {
		t.Fatalf("rabbit url: want %q got %q", want, url)
	}
}

func TestRabbitProducerFailFast(t *testing.T) {
	setupConf()
	// Unreachable rabbit: dial fails fast, the call only logs and returns.
	(&MQRabbitService{}).Producer("t", []byte("x"))
	(&MQRabbitService{}).Consumer("t", make(chan []byte, 1), func(b []byte) {})
}

func TestMQMsgJSON(t *testing.T) {
	in := MQMsg{Topic: "t1", Message: "m1", SendTime: "2021-01-01 00:00:00"}
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out MQMsg
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out != in {
		t.Fatalf("round trip mismatch: %+v != %+v", out, in)
	}
}

func TestMQDeviceStruct(t *testing.T) {
	d := MQDevice{Type: "add", Topic: "t", Device: "d"}
	if d.Type != "add" || d.Topic != "t" || d.Device != "d" {
		t.Fatalf("unexpected mq device: %+v", d)
	}
}
