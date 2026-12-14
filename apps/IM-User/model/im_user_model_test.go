package model

// Unit tests for the IM-User model helpers (uid splitting and table naming).
// The DAO layer needs MySQL and is not exercised here.

import (
	"testing"

	"github.com/mangenotwork/extras/apps/IM-User/global"
)

func TestSplitUId(t *testing.T) {
	cases := []struct {
		name    string
		uid     string
		wantTid int
		wantID  int
	}{
		{"empty", "", 0, 0},
		{"too short 1", "1", 0, 0},
		{"too short 3", "123", 0, 0},
		{"exactly four", "1234", 1234, 0},
		{"standard uid", "0012123", 12, 123},
		{"standard uid 2", "0005006789", 5, 6789},
		{"non numeric prefix", "abcd123", 0, 123},
		{"non numeric suffix", "0012abc", 12, 0},
		{"leading zeros", "0000", 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tid, id := SplitUId(tc.uid)
			if tid != tc.wantTid || id != tc.wantID {
				t.Fatalf("SplitUId(%q): want (%d,%d) got (%d,%d)", tc.uid, tc.wantTid, tc.wantID, tid, id)
			}
		})
	}
}

func TestSplitUIdConsistentWithTableName(t *testing.T) {
	uid := "00030042"
	tid, id := SplitUId(uid)
	if tid != 3 {
		t.Fatalf("table id: want 3 got %d", tid)
	}
	u := &UserBase{TableId: tid, ID: id, UId: uid}
	if name := u.TableName(); name != "user_base_3" {
		t.Fatalf("TableName: want user_base_3 got %q", name)
	}
}

func TestUserBaseTableName(t *testing.T) {
	cases := []struct {
		tableId int
		want    string
	}{
		{0, "user_base_0"},
		{1, "user_base_1"},
	}
	for _, tc := range cases {
		u := &UserBase{TableId: tc.tableId}
		if got := u.TableName(); got != tc.want {
			t.Fatalf("TableName(%d): want %q got %q", tc.tableId, tc.want, got)
		}
	}
}

func TestMaxUserBaseTable(t *testing.T) {
	if global.MaxUserBaseTable != 2 {
		t.Fatalf("MaxUserBaseTable changed: %d", global.MaxUserBaseTable)
	}
	if global.UserBaseTableName != "user_base_%d" {
		t.Fatalf("UserBaseTableName changed: %q", global.UserBaseTableName)
	}
}
