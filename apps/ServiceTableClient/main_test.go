package main

// Smoke test for the ServiceTableClient sample. It is a placeholder program with
// no business logic (apihttp/udphttp only contain doc comments), so the checks
// are limited to "main returns" and "no panic".

import (
	"testing"
	"time"
)

func TestMainDoesNotPanic(t *testing.T) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		main()
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("main() did not return")
	}
}
