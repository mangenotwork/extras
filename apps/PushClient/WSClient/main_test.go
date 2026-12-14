package main

// Unit tests for the PushClient websocket sample. main() connects to a remote
// push server, so only the env helper and the default URL are asserted.

import "testing"

func TestEnvOrDefault(t *testing.T) {
	t.Setenv("PUSH_WS_URL", "")
	if got := envOr("PUSH_WS_URL", "ws://192.168.0.9:1241"); got != "ws://192.168.0.9:1241" {
		t.Fatalf("default: got %q", got)
	}
	t.Setenv("PUSH_WS_URL", "ws://127.0.0.1:1241")
	if got := envOr("PUSH_WS_URL", "ws://192.168.0.9:1241"); got != "ws://127.0.0.1:1241" {
		t.Fatalf("override: got %q", got)
	}
}
