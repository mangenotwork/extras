package model

// Unit tests for the IM-Msg message model: sharding hash + table name, message
// struct json codec and the enum constants. All logic here is pure in-memory.

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/mangenotwork/extras/apps/IM-Msg/global"
)

func TestHashFuncOneToOne(t *testing.T) {
	cases := []struct {
		name      string
		from      string
		to        string
		group     string
		wantTable string
	}{
		{"simple", "1001", "2002", "", "msg_1"},
	{"same uid", "1001", "1001", "", "msg_0"},
		{"bucket wrap", "11", "21", "", "msg_0"},
		{"large ids", "123456", "654321", "", "msg_5"},
		{"group fallback", "1001", "", "5005", "msg_4"},
		{"non numeric", "abc", "xyz", "", "msg_0"},
		{"negative ids", "-55", "-33", "", "msg_2"},
		{"group preferred over empty to", "7", "", "8", "msg_1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := hashFunc(tc.from, tc.to, tc.group); got < 0 {
				t.Fatalf("hash must not be negative: %d", got)
			}
			msg := &Message{}
			if got := msg.TableName(tc.from, tc.to, tc.group); got != tc.wantTable {
				t.Fatalf("TableName: want %q got %q", tc.wantTable, got)
			}
		})
	}
}

func TestHashFuncRange(t *testing.T) {
	for from := 0; from < 100; from++ {
		for to := 0; to < 100; to += 7 {
			h := hashFunc(fmt.Sprintf("%d", from), fmt.Sprintf("%d", to), "")
			if h < 0 || h >= int64(global.MaxMsgTable) {
				t.Fatalf("hash out of range: from=%d to=%d hash=%d", from, to, h)
			}
			table := new(Message).TableName(fmt.Sprintf("%d", from), fmt.Sprintf("%d", to), "")
			if table != fmt.Sprintf(global.MsgTableName, h) {
				t.Fatalf("table name mismatch for hash %d: %q", h, table)
			}
		}
	}
}

func TestHashFuncSymmetric(t *testing.T) {
	pairs := [][2]string{{"1001", "2002"}, {"111", "222"}, {"9999", "1"}}
	for _, p := range pairs {
		if a, b := hashFunc(p[0], p[1], ""), hashFunc(p[1], p[0], ""); a != b {
			t.Fatalf("hash must be symmetric for %v: %d != %d", p, a, b)
		}
	}
}

func TestHashFuncGroupAndToOneEquivalence(t *testing.T) {
	// A group id is only used when the direct receiver id parses to 0.
	if hashFunc("7", "", "800") != hashFunc("7", "800", "") {
		t.Fatal("group fallback should hash like a direct id")
	}
}

func TestMessageTableName(t *testing.T) {
	msg := &Message{FromUid: "1001", ToUid: "2002"}
	if got := msg.TableName(msg.FromUid, msg.ToUid, ""); got != "msg_1" {
		t.Fatalf("table: want msg_1 got %q", got)
	}
}

func TestMessageJSONRoundTrip(t *testing.T) {
	in := Message{
		ID:            1,
		SendType:      SendType_OneToOne,
		FromUid:       "1001",
		FromName:      "a",
		FromAvatar:    "",
		ToUid:         "2002",
		ToName:        "b",
		ToGroupId:     "",
		ContentType:   MsgType_TEXT,
		Content:       []byte("hello"),
		SendTime:      1797226826,
		Device:        "dev-1",
		Source:        "windows",
	}
	b, err := json.Marshal(&in)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out Message
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out.ID != in.ID || out.SendType != in.SendType || out.FromUid != in.FromUid || out.ToUid != in.ToUid {
		t.Fatalf("round trip mismatch: %+v != %+v", out, in)
	}
	if string(out.Content) != "hello" {
		t.Fatalf("content: want hello got %q", string(out.Content))
	}
	if out.Device != "dev-1" || out.Source != "windows" {
		t.Fatalf("device/source mismatch: %+v", out)
	}
	// []byte is json encoded as base64
	if !json.Valid(b) {
		t.Fatalf("invalid json: %s", string(b))
	}
}

func TestSendTypeConstants(t *testing.T) {
	want := map[string]int{
		"SendType_OneToOne": SendType_OneToOne,
		"SendType_Group":    SendType_Group,
		"SendType_SYS":      SendType_SYS,
		"SendType_Inform":   SendType_Inform,
	}
	expect := map[string]int{
		"SendType_OneToOne": 1,
		"SendType_Group":    2,
		"SendType_SYS":      3,
		"SendType_Inform":   4,
	}
	for k, v := range want {
		if v != expect[k] {
			t.Fatalf("%s: want %d got %d", k, expect[k], v)
		}
	}
}

func TestMsgTypeConstants(t *testing.T) {
	expect := map[string]int{
		"MsgType_TEXT":     0,
		"MsgType_IMAGE":    1,
		"MsgType_AUDIO":    2,
		"MsgType_VIDEO":    3,
		"MsgType_FILE":     4,
		"MsgType_LOCATION": 5,
		"MsgType_COMMAND":  6,
		"MsgType_Custom":   7,
	}
	got := map[string]int{
		"MsgType_TEXT":     MsgType_TEXT,
		"MsgType_IMAGE":    MsgType_IMAGE,
		"MsgType_AUDIO":    MsgType_AUDIO,
		"MsgType_VIDEO":    MsgType_VIDEO,
		"MsgType_FILE":     MsgType_FILE,
		"MsgType_LOCATION": MsgType_LOCATION,
		"MsgType_COMMAND":  MsgType_COMMAND,
		"MsgType_Custom":   MsgType_Custom,
	}
	for k, v := range expect {
		if got[k] != v {
			t.Fatalf("%s: want %d got %d", k, v, got[k])
		}
	}
}

func TestMessageSenderAndReceiverStructs(t *testing.T) {
	from := &FromUser{Uid: "1", Name: "a", Avatar: "x"}
	to := &ToUser{Uid: "2", Name: "b", Avatar: "y"}
	group := &ToGroup{Id: 3, Name: "g", Avatar: "z"}
	if from.Uid != "1" || to.Uid != "2" || group.Name != "g" {
		t.Fatal("struct field mismatch")
	}
}

func TestSendOneToOneStub(t *testing.T) {
	// SendOneToOne is still a stub in this tree: calling it must be a no-op.
	msg := &Message{}
	msg.SendOneToOne(&FromUser{Uid: "1"}, &ToUser{Uid: "2"})
	if msg.FromUid != "" || msg.ToUid != "" {
		t.Fatalf("stub must not mutate the message: %+v", msg)
	}
}
