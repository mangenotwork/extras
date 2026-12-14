package service

// Unit tests for the IM-Conn service command payloads.

import (
	"testing"
)

func TestLoginCmdSerialize(t *testing.T) {
	in := map[string]interface{}{
		"account":  "a11",
		"password": "123456",
		"device":   "dev-1",
		"source":   "windows",
	}
	cmd := NewLoginCmd()
	if err := cmd.Serialize(in); err != nil {
		t.Fatalf("Serialize: %v", err)
	}
	if cmd.Account != "a11" || cmd.Password != "123456" || cmd.Device != "dev-1" || cmd.Source != "windows" {
		t.Fatalf("unexpected result: %+v", cmd)
	}
}

func TestLoginCmdSerializeJSONString(t *testing.T) {
	// Serialize marshals its argument first, so a json *string* becomes a quoted
	// json string and cannot be unmarshalled into the struct: it must error.
	cmd := NewLoginCmd()
	if err := cmd.Serialize(`{"account":"a@b"}`); err == nil {
		t.Fatalf("expected error, got %+v", cmd)
	}
}

func TestLoginCmdSerializeInvalid(t *testing.T) {
	cases := []struct {
		name string
		data interface{}
	}{
		{"string", "not-an-object"},
		{"number", 42},
		{"bool", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := NewLoginCmd()
			if err := cmd.Serialize(tc.data); err == nil {
				t.Fatalf("expected error for %T payload", tc.data)
			}
		})
	}
}

func TestLoginCmdSerializeNull(t *testing.T) {
	cmd := NewLoginCmd()
	if err := cmd.Serialize(nil); err != nil {
		t.Fatalf("null payload must not error: %v", err)
	}
	if cmd.Account != "" || cmd.Password != "" {
		t.Fatalf("null payload should leave the struct empty: %+v", cmd)
	}
}

func TestNewLoginCmd(t *testing.T) {
	if cmd := NewLoginCmd(); cmd == nil {
		t.Fatal("NewLoginCmd returned nil")
	}
}
