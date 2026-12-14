package global

import "testing"

func TestTableConstants(t *testing.T) {
	if MsgTableName != "msg_%d" {
		t.Fatalf("MsgTableName changed: %q", MsgTableName)
	}
	if MaxMsgTable != 10 {
		t.Fatalf("MaxMsgTable changed: %d", MaxMsgTable)
	}
	// the sharding modulus must be usable as a divisor
	if MaxMsgTable <= 0 {
		t.Fatal("MaxMsgTable must be positive")
	}
}
