package service

import (
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// echoOnceServer 接收一个连接、回显一次数据后关闭连接。
// 关闭连接很重要：handleClientRequest2/handleClientRequest 的双向 io.Copy 在任一方向
// 结束后并不会主动关闭另一方向，对端不关闭时 handler 会一直阻塞（生产代码的隐患）。
func echoOnceServer(t *testing.T) *net.TCPAddr {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("启动 echo server 失败: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		buf := make([]byte, 4096)
		n, err := c.Read(buf)
		if n > 0 {
			_, _ = c.Write(buf[:n])
		}
		_ = err
	}()
	return ln.Addr().(*net.TCPAddr)
}

func httpResponder(t *testing.T, body string) *net.TCPAddr {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("启动 http responder 失败: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		buf := make([]byte, 4096)
		_, _ = c.Read(buf) // 读到转发的 HTTP 请求
		_, _ = c.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: " + itoa(len(body)) + "\r\n\r\n" + body))
	}()
	return ln.Addr().(*net.TCPAddr)
}

func deadPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("获取空闲端口失败: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}

func newPipe(t *testing.T) (client, server net.Conn) {
	t.Helper()
	client, server = net.Pipe()
	_ = client.SetDeadline(time.Now().Add(5 * time.Second))
	t.Cleanup(func() {
		_ = client.Close()
		_ = server.Close()
	})
	return
}

func waitDone(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("handler 未在 5s 内退出")
	}
}

func socksGreeting(t *testing.T, client net.Conn) {
	t.Helper()
	if _, err := client.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		t.Fatalf("写 SOCKS5 greeting 失败: %v", err)
	}
	resp := make([]byte, 2)
	if _, err := io.ReadFull(client, resp); err != nil {
		t.Fatalf("读 greeting 响应失败: %v", err)
	}
	if resp[0] != 0x05 || resp[1] != 0x00 {
		t.Fatalf("greeting 响应 = %v, want [5 0]", resp)
	}
}

func socksConnectIPv4(t *testing.T, client net.Conn, addr *net.TCPAddr) {
	t.Helper()
	ip := addr.IP.To4()
	req := []byte{
		0x05, 0x01, 0x00, 0x01,
		ip[0], ip[1], ip[2], ip[3],
		byte(addr.Port >> 8), byte(addr.Port & 0xff),
	}
	if _, err := client.Write(req); err != nil {
		t.Fatalf("写 CONNECT 请求失败: %v", err)
	}
	resp := make([]byte, 10)
	if _, err := io.ReadFull(client, resp); err != nil {
		t.Fatalf("读 CONNECT 响应失败: %v", err)
	}
	if resp[0] != 0x05 || resp[1] != 0x00 {
		t.Fatalf("CONNECT 响应 = %v, want [5 0 ...]", resp)
	}
}

func TestHandleClientRequest2IPv4(t *testing.T) {
	echo := echoOnceServer(t)
	client, server := newPipe(t)
	done := make(chan struct{})
	go func() {
		handleClientRequest2(server)
		close(done)
	}()

	socksGreeting(t, client)
	socksConnectIPv4(t, client, echo)

	// 经过 SOCKS5 隧道做 echo
	payload := []byte("hello-ipv4")
	if _, err := client.Write(payload); err != nil {
		t.Fatalf("写隧道数据失败: %v", err)
	}
	got := make([]byte, len(payload))
	if _, err := io.ReadFull(client, got); err != nil {
		t.Fatalf("读回显数据失败: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("回显 = %q, want %q", got, payload)
	}

	_ = client.Close()
	waitDone(t, done)
}

func TestHandleClientRequest2Domain(t *testing.T) {
	echo := echoOnceServer(t)
	client, server := newPipe(t)
	done := make(chan struct{})
	go func() {
		handleClientRequest2(server)
		close(done)
	}()

	socksGreeting(t, client)

	// ATYP=0x03 域名。注意实现忽略 b[4] 的域名长度，直接取 b[5:n-2]。
	host := "127.0.0.1"
	req := []byte{0x05, 0x01, 0x00, 0x03, byte(len(host))}
	req = append(req, []byte(host)...)
	req = append(req, byte(echo.Port>>8), byte(echo.Port&0xff))
	if _, err := client.Write(req); err != nil {
		t.Fatalf("写域名 CONNECT 请求失败: %v", err)
	}
	resp := make([]byte, 10)
	if _, err := io.ReadFull(client, resp); err != nil {
		t.Fatalf("读 CONNECT 响应失败: %v", err)
	}
	if resp[0] != 0x05 || resp[1] != 0x00 {
		t.Fatalf("CONNECT 响应 = %v", resp)
	}

	payload := []byte("hello-domain")
	if _, err := client.Write(payload); err != nil {
		t.Fatalf("写隧道数据失败: %v", err)
	}
	got := make([]byte, len(payload))
	if _, err := io.ReadFull(client, got); err != nil {
		t.Fatalf("读回显数据失败: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("回显 = %q, want %q", got, payload)
	}

	_ = client.Close()
	waitDone(t, done)
}

func TestHandleClientRequest2UnknownAtyp(t *testing.T) {
	client, server := newPipe(t)
	done := make(chan struct{})
	go func() {
		handleClientRequest2(server)
		close(done)
	}()

	socksGreeting(t, client)

	// ATYP=0x02 未处理 -> host 为空 -> 连接失败后 handler 直接返回
	port := deadPort(t)
	req := []byte{0x05, 0x01, 0x00, 0x02, 0, 0, 0, 0, byte(port >> 8), byte(port & 0xff)}
	if _, err := client.Write(req); err != nil {
		t.Fatalf("写请求失败: %v", err)
	}
	// 不应收到成功响应，连接会被关闭
	_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 10)
	n, err := client.Read(buf)
	if err == nil && n >= 2 && buf[0] == 0x05 && buf[1] == 0x00 {
		t.Fatalf("未支持的 ATYP 不应返回成功响应: %v", buf[:n])
	}
	waitDone(t, done)
}

func TestHandleClientRequest2NonSocks(t *testing.T) {
	client, server := newPipe(t)
	done := make(chan struct{})
	go func() {
		handleClientRequest2(server)
		close(done)
	}()

	if _, err := client.Write([]byte{0x04, 0x01, 0x00}); err != nil {
		t.Fatalf("写 SOCKS4 请求失败: %v", err)
	}
	_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := client.Read(make([]byte, 10)); err == nil {
		t.Fatalf("非 SOCKS5 请求不应得到响应")
	}
	waitDone(t, done)
}

// handleClientRequest2(nil) 会在 recover 内因 client.RemoteAddr() panic 并安全返回。
func TestHandleClientRequest2NilConn(t *testing.T) {
	handleClientRequest2(nil) // 不应 panic 到测试
}

func TestHandleClientRequestGETForward(t *testing.T) {
	responder := httpResponder(t, "ok")
	client, server := newPipe(t)
	done := make(chan struct{})
	go func() {
		handleClientRequest(server)
		close(done)
	}()

	req := "GET http://" + responder.String() + "/x HTTP/1.1\r\nHost: " + responder.String() + "\r\n\r\n"
	if _, err := client.Write([]byte(req)); err != nil {
		t.Fatalf("写 HTTP 请求失败: %v", err)
	}

	_ = client.SetReadDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 256)
	n, err := client.Read(buf)
	if err != nil {
		t.Fatalf("读转发响应失败: %v", err)
	}
	body := string(buf[:n])
	if !strings.Contains(body, "200 OK") || !strings.Contains(body, "ok") {
		t.Fatalf("转发响应 = %q", body)
	}

	_ = client.Close()
	waitDone(t, done)
}

func TestHandleClientRequestCONNECT(t *testing.T) {
	echo := echoOnceServer(t)
	client, server := newPipe(t)
	done := make(chan struct{})
	go func() {
		handleClientRequest(server)
		close(done)
	}()

	// 当前实现只能从 url.Parse 的 Host 取地址，标准 "host:port" CONNECT 会被解析成 Opaque，
	// 因此这里用 http:// 形式覆盖 CONNECT 分支。
	req := "CONNECT http://" + echo.String() + "/ HTTP/1.1\r\nHost: x\r\n\r\n"
	if _, err := client.Write([]byte(req)); err != nil {
		t.Fatalf("写 CONNECT 请求失败: %v", err)
	}
	expect := "HTTP/1.1 200 Connection established\r\n\r\n"
	buf := make([]byte, len(expect))
	if _, err := io.ReadFull(client, buf); err != nil {
		t.Fatalf("读 CONNECT 响应失败: %v", err)
	}
	if string(buf) != expect {
		t.Fatalf("CONNECT 响应 = %q, want %q", string(buf), expect)
	}

	// 之后应建立双向隧道
	payload := []byte("ping")
	if _, err := client.Write(payload); err != nil {
		t.Fatalf("写隧道数据失败: %v", err)
	}
	got := make([]byte, len(payload))
	if _, err := io.ReadFull(client, got); err != nil {
		t.Fatalf("读回显失败: %v", err)
	}
	if string(got) != "ping" {
		t.Fatalf("回显 = %q", got)
	}

	_ = client.Close()
	waitDone(t, done)
}

// SockerRun 监听硬编码的 :8111，且没有停止入口，不适合单元测试启动。
func TestSockerRunSkip(t *testing.T) {
	t.Skip("SockerRun 硬编码监听 :8111 且无关闭入口，跳过（其处理逻辑已通过 handleClientRequest2 覆盖）")
}
