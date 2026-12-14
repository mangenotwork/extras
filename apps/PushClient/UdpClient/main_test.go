package main

// Unit tests for the PushClient UDP sample. Only the env helpers are covered:
// main() dials a remote UDP server, sends Auth and loops forever.

import "testing"

func TestEnvOrDefault(t *testing.T) {
	t.Setenv("PUSH_UDP_HOST", "")
	if got := envOr("PUSH_UDP_HOST", "127.0.0.1"); got != "127.0.0.1" {
		t.Fatalf("host default: got %q", got)
	}
	t.Setenv("PUSH_UDP_HOST", "10.0.0.1")
	if got := envOr("PUSH_UDP_HOST", "127.0.0.1"); got != "10.0.0.1" {
		t.Fatalf("host override: got %q", got)
	}
}

func TestEnvIntOrDefault(t *testing.T) {
	cases := []struct {
		name string
		env  string
		want int
	}{
		{"unset", "", 1244},
		{"valid", "1245", 1245},
		{"invalid", "abc", 1244},
		{"float", "12.5", 1244},
		{"empty again", "", 1244},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PUSH_UDP_PORT", tc.env)
			if got := envInt("PUSH_UDP_PORT", 1244); got != tc.want {
				t.Fatalf("envInt(%q): want %d got %d", tc.env, tc.want, got)
			}
		})
	}
}

func TestEnvIntNegativeValue(t *testing.T) {
	// strconv.Atoi accepts a negative value: the helper returns it verbatim and
	// the caller will fail when dialing. Pinned as current behaviour.
	t.Setenv("PUSH_UDP_PORT", "-1")
	if got := envInt("PUSH_UDP_PORT", 1244); got != -1 {
		t.Fatalf("want -1 got %d", got)
	}
}
