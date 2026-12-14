package main

// Unit tests for the IM-Test UDP sample. The receive callback sleeps and sends
// over the network, so it is not called here; the env helpers, the CmdData codec
// and the login payload shape are covered.

import (
	"encoding/json"
	"testing"
)

func TestEnvOrDefault(t *testing.T) {
	t.Setenv("IM_UDP_HOST", "")
	if got := envOr("IM_UDP_HOST", "192.168.0.9"); got != "192.168.0.9" {
		t.Fatalf("host default: got %q", got)
	}
	t.Setenv("IM_UDP_HOST", "127.0.0.1")
	if got := envOr("IM_UDP_HOST", "192.168.0.9"); got != "127.0.0.1" {
		t.Fatalf("host override: got %q", got)
	}
}

func TestEnvIntOrDefault(t *testing.T) {
	cases := []struct {
		name string
		env  string
		want int
	}{
		{"unset", "", 29124},
		{"valid", "29125", 29125},
		{"invalid", "not-a-port", 29124},
		{"negative", "-29124", -29124},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("IM_UDP_PORT", tc.env)
			if got := envInt("IM_UDP_PORT", 29124); got != tc.want {
				t.Fatalf("envInt(%q): want %d got %d", tc.env, tc.want, got)
			}
		})
	}
}

func TestCmdDataJSON(t *testing.T) {
	in := CmdData{Cmd: "Hello", Token: "abc", Data: nil, Code: 0}
	b, err := json.Marshal(&in)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out CmdData
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out.Cmd != "Hello" || out.Token != "abc" {
		t.Fatalf("round trip mismatch: %+v", out)
	}
}

func TestLoginPayloadShape(t *testing.T) {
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
}

func TestHelloPayloadShape(t *testing.T) {
	// the sample builds the Hello frame by string concatenation of the token
	payload := []byte(`{"cmd":"Hello","token":"tok-1"}`)
	var cmd CmdData
	if err := json.Unmarshal(payload, &cmd); err != nil {
		t.Fatalf("invalid payload: %v", err)
	}
	if cmd.Cmd != "Hello" || cmd.Token != "tok-1" {
		t.Fatalf("unexpected frame: %+v", cmd)
	}
}
