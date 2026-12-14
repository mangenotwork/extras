package main

// Unit tests for the GrpcClient sample program. It only talks to remote gRPC
// services, so tests cover the env helpers and the built-in default addresses;
// no RPC is ever issued.

import "testing"

func TestEnvOrDefaults(t *testing.T) {
	cases := []struct {
		key      string
		want     string
	}{
		{"BLOCKWORD_GRPC_ADDR", "192.168.0.9:11232"},
		{"WORDHELPER_GRPC_ADDR", "192.168.0.9:11252"},
	}
	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			t.Setenv(tc.key, "") // empty env value must fall back to the default
			if got := envOr(tc.key, tc.want); got != tc.want {
				t.Fatalf("%s unset: want %q got %q", tc.key, tc.want, got)
			}
			t.Setenv(tc.key, "127.0.0.1:9999")
			if got := envOr(tc.key, tc.want); got != "127.0.0.1:9999" {
				t.Fatalf("%s override: want 127.0.0.1:9999 got %q", tc.key, got)
			}
		})
	}
}

func TestEnvOrDefaultIsReturnedWhenUnset(t *testing.T) {
	t.Setenv("GRPC_CLIENT_UNIT_TEST_KEY", "")
	if got := envOr("GRPC_CLIENT_UNIT_TEST_KEY", "fallback"); got != "fallback" {
		t.Fatalf("want fallback got %q", got)
	}
}
