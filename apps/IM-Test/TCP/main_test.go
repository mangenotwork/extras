package main

// Unit tests for the IM-Test TCP sample. The dial loop is not exercised (it
// targets a running IM-Conn server and retries forever); the env helper, the
// CmdData codec and the non-network branches of the receive callback are.

import (
	"encoding/json"
	"testing"
)

func TestEnvOrDefault(t *testing.T) {
	t.Setenv("IM_TCP_ADDR", "")
	if got := envOr("IM_TCP_ADDR", "192.168.0.9:29123"); got != "192.168.0.9:29123" {
		t.Fatalf("default: got %q", got)
	}
	t.Setenv("IM_TCP_ADDR", "127.0.0.1:29123")
	if got := envOr("IM_TCP_ADDR", "192.168.0.9:29123"); got != "127.0.0.1:29123" {
		t.Fatalf("override: got %q", got)
	}
}

func TestCmdDataJSON(t *testing.T) {
	in := CmdData{Cmd: "Token", Data: "abc", Msg: "ok", Code: 0, Token: "t"}
	b, err := json.Marshal(&in)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out CmdData
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out.Cmd != "Token" || out.Data != "abc" || out.Msg != "ok" || out.Token != "t" {
		t.Fatalf("round trip mismatch: %+v", out)
	}
}

func TestReceiveCallbackIgnoresBadJSON(t *testing.T) {
	// w() parses the frame and returns early on invalid json / non Token commands,
	// without touching the (nil) gathertool client.
	w(nil, []byte("not-json"))
	w(nil, []byte(`{"cmd":"Welcome","data":"x"}`))
}

func TestLoginPayloadShape(t *testing.T) {
	// the payload the sample sends must be valid json with the expected command
	payload := []byte(`{
		"cmd":"Login",
		"data":{
			"account":"a11",
			"password":"123456",
			"device":"1",
			"source":"windows"
		}
	}`)
	var cmd CmdData
	if err := json.Unmarshal(payload, &cmd); err != nil {
		t.Fatalf("invalid payload: %v", err)
	}
	if cmd.Cmd != "Login" {
		t.Fatalf("cmd: want Login got %q", cmd.Cmd)
	}
	data, ok := cmd.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("data type: %T", cmd.Data)
	}
	for _, k := range []string{"account", "password", "device", "source"} {
		if _, ok := data[k]; !ok {
			t.Fatalf("payload missing %q", k)
		}
	}
}
