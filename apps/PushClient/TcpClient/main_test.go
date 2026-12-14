package main

// Unit tests for the PushClient TCP sample. The dial loops are not exercised
// (they require a running Push server and retry forever); the env helper and the
// TcpClient transport wrappers are tested against a local loopback listener.

import (
	"net"
	"testing"
	"time"
)

func TestEnvOrDefault(t *testing.T) {
	t.Setenv("PUSH_TCP_ADDR", "")
	if got := envOr("PUSH_TCP_ADDR", "192.168.0.9:1243"); got != "192.168.0.9:1243" {
		t.Fatalf("default: got %q", got)
	}
	t.Setenv("PUSH_TCP_ADDR", "127.0.0.1:1243")
	if got := envOr("PUSH_TCP_ADDR", "192.168.0.9:1243"); got != "127.0.0.1:1243" {
		t.Fatalf("override: got %q", got)
	}
}

func loopbackClient(t *testing.T) (*TcpClient, net.Conn) {
	t.Helper()
	l, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	serverConn := make(chan net.Conn, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		serverConn <- c
	}()
	conn, err := net.DialTCP("tcp", nil, l.Addr().(*net.TCPAddr))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	var srv net.Conn
	select {
	case srv = <-serverConn:
	case <-time.After(2 * time.Second):
		t.Fatalf("accept timeout")
	}
	client := &TcpClient{
		Connection: conn,
		HawkServer: l.Addr().(*net.TCPAddr),
		StopChan:   make(chan struct{}),
		CmdChan:    make(chan string),
	}
	t.Cleanup(func() {
		_ = conn.Close()
		_ = srv.Close()
		_ = l.Close()
	})
	return client, srv
}

func TestTcpClientSendReadAddr(t *testing.T) {
	client, srv := loopbackClient(t)

	if client.Addr() == "" {
		t.Fatal("Addr() must not be empty")
	}
	if _, err := client.Send([]byte("ping")); err != nil {
		t.Fatalf("Send: %v", err)
	}
	buf := make([]byte, 16)
	_ = srv.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, err := srv.Read(buf)
	if err != nil {
		t.Fatalf("server read: %v", err)
	}
	if string(buf[:n]) != "ping" {
		t.Fatalf("server got %q", string(buf[:n]))
	}

	if _, err := srv.Write([]byte("pong")); err != nil {
		t.Fatalf("server write: %v", err)
	}
	_ = client.Connection.SetReadDeadline(time.Now().Add(2 * time.Second))
	m, err := client.Read(buf)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if string(buf[:m]) != "pong" {
		t.Fatalf("client got %q", string(buf[:m]))
	}
}

func TestTcpClientStopAndReConn(t *testing.T) {
	client, _ := loopbackClient(t)
	client.RConn = make(chan struct{}, 1)

	// Stop pushes into StopChan; the main loop would consume it.
	done := make(chan struct{})
	go func() {
		<-client.StopChan
		close(done)
	}()
	client.Stop()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop did not signal StopChan")
	}

	client.ReConn() // buffered channel: returns immediately
}

func TestTcpClientCloseSignalsGlobal(t *testing.T) {
	client, _ := loopbackClient(t)
	done := make(chan bool, 1)
	go func() { done <- <-RConn }()
	client.Close()
	select {
	case v := <-done:
		if !v {
			t.Fatal("Close must signal the global RConn channel")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not signal RConn")
	}
}
