package main

// Unit tests for the IM-Test websocket sample. main() performs an HTTP login and
// then connects to a remote websocket, so only the env helpers and their default
// URLs are asserted here.

import "testing"

func TestEnvOrDefaults(t *testing.T) {
	cases := []struct {
		key  string
		def  string
	}{
		{"IM_LOGIN_URL", "http://192.168.0.9:29127/login"},
		{"IM_WS_URL", "ws://192.168.0.9:29121"},
	}
	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			t.Setenv(tc.key, "")
			if got := envOr(tc.key, tc.def); got != tc.def {
				t.Fatalf("%s default: want %q got %q", tc.key, tc.def, got)
			}
			t.Setenv(tc.key, "http://127.0.0.1:1/x")
			if got := envOr(tc.key, tc.def); got != "http://127.0.0.1:1/x" {
				t.Fatalf("%s override: got %q", tc.key, got)
			}
		})
	}
}
