package utils

import (
	"net"
	"strings"
	"testing"
)

func TestGetIpFromAddr(t *testing.T) {
	cases := []struct {
		name string
		addr net.Addr
		want string // 期望的 IPv4 字符串, 空表示 nil
	}{
		{"ipnet-v4", &net.IPNet{IP: net.ParseIP("192.168.1.10")}, "192.168.1.10"},
		{"ipnet-loopback", &net.IPNet{IP: net.ParseIP("127.0.0.1")}, ""},
		{"ipnet-v6", &net.IPNet{IP: net.ParseIP("fe80::1")}, ""},
		{"ipaddr-v4", &net.IPAddr{IP: net.ParseIP("10.0.0.2")}, "10.0.0.2"},
		{"ipaddr-loopback", &net.IPAddr{IP: net.ParseIP("127.0.0.1")}, ""},
		{"unsupported", &net.TCPAddr{IP: net.ParseIP("8.8.8.8"), Port: 80}, ""},
	}
	for _, c := range cases {
		got := getIpFromAddr(c.addr)
		if c.want == "" {
			if got != nil {
				t.Errorf("%s: getIpFromAddr = %v, want nil", c.name, got)
			}
			continue
		}
		if got == nil {
			t.Errorf("%s: getIpFromAddr = nil, want %v", c.name, c.want)
			continue
		}
		if got.String() != c.want {
			t.Errorf("%s: getIpFromAddr = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestGetIp 网络可能不可达, 因此只做一致性与格式断言, 不断言具体 IP
func TestGetIp(t *testing.T) {
	ip, err := GetIp()
	if err != nil {
		// 离线/无外网 IPv4 时返回错误, 属于预期路径
		if ip != "" {
			t.Logf("GetIp returned ip=%q together with err=%v", ip, err)
		}
		return
	}
	if ip == "" {
		t.Fatalf("GetIp err = nil but ip is empty")
	}
	parsed := net.ParseIP(ip)
	if parsed == nil {
		t.Fatalf("GetIp = %q, not a valid ip", ip)
	}
	if parsed.IsLoopback() {
		t.Fatalf("GetIp = %q, should not be loopback", ip)
	}
	if parsed.To4() == nil {
		t.Fatalf("GetIp = %q, want ipv4", ip)
	}
}

func TestLocalIPv4s(t *testing.T) {
	ips, err := LocalIPv4s()
	if err != nil {
		t.Logf("LocalIPv4s err = %v (网络不可用时属于预期路径)", err)
		return
	}
	for _, ip := range ips {
		parsed := net.ParseIP(ip)
		if parsed == nil {
			t.Fatalf("LocalIPv4s returned invalid ip %q", ip)
		}
		if parsed.To4() == nil {
			t.Fatalf("LocalIPv4s returned non-ipv4 %q", ip)
		}
		if parsed.IsLoopback() {
			t.Fatalf("LocalIPv4s returned loopback %q", ip)
		}
		if strings.Contains(ip, "/") {
			t.Fatalf("LocalIPv4s returned ip with mask %q", ip)
		}
	}
}

func TestGetLocalIP(t *testing.T) {
	ip, err := GetLocalIP()
	if err != nil {
		if ip != "" {
			t.Logf("GetLocalIP returned ip=%q with err=%v", ip, err)
		}
		return
	}
	parsed := net.ParseIP(ip)
	if parsed == nil || parsed.To4() == nil || parsed.IsLoopback() {
		t.Fatalf("GetLocalIP = %q, want non-loopback ipv4", ip)
	}
}
