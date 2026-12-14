package engine

// The IM-Msg engine entry points are still stubs that only log from a goroutine.
// These smoke tests make sure they start and return without panicking; the real
// HTTP/gRPC servers are not part of this tree yet.

import (
	"testing"
	"time"
)

func TestStartHTTP(t *testing.T) {
	StartHTTP()
}

func TestStartRPC(t *testing.T) {
	StartRPC()
}

func TestStartJob(t *testing.T) {
	StartJob()
}

func TestStartersDoNotPanic(t *testing.T) {
	StartJob()
	StartHTTP()
	StartRPC()
	time.Sleep(50 * time.Millisecond)
}
