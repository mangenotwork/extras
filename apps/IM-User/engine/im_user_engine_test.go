package engine

// The IM-User engine starts a real HTTP/gRPC server on the ports from conf; both
// bind fixed addresses and offer no shutdown handle, so they are only smoke
// tested through the job stub. Server startup itself is covered indirectly by
// the handler package tests.

import (
	"testing"
	"time"
)

func TestStartJob(t *testing.T) {
	StartJob()
}

func TestStartJobReturnsImmediately(t *testing.T) {
	done := make(chan struct{})
	go func() {
		StartJob()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("StartJob must return immediately")
	}
	time.Sleep(20 * time.Millisecond)
}
