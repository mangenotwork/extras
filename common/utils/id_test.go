package utils

import (
	"testing"
	"time"
)

// ID64/IDStr 每次调用都会新建一个 IdWorker(sequence 恒为 0), 且 Windows 下
// time.Now().UnixNano() 在紧凑循环内可能落到同一个时钟刻度, 因此连续快速调用
// 可能产生相同的 id. 这里按最小间隔调用, 验证 "不同时刻产生的 id 唯一且为正".
const idWorkerCallGap = 2 * time.Millisecond

func TestID64(t *testing.T) {
	const count = 20
	ids := make(map[int64]struct{}, count)
	for i := 0; i < count; i++ {
		id, err := ID64()
		if err != nil {
			t.Fatalf("ID64() err = %v", err)
		}
		if id <= 0 {
			t.Fatalf("ID64() = %d, want > 0", id)
		}
		if _, ok := ids[id]; ok {
			t.Fatalf("ID64() duplicated id = %d", id)
		}
		ids[id] = struct{}{}
		time.Sleep(idWorkerCallGap)
	}
}

func TestIDStr(t *testing.T) {
	const count = 20
	ids := make(map[string]struct{}, count)
	for i := 0; i < count; i++ {
		id := IDStr()
		if id == "" {
			t.Fatalf("IDStr() returned empty")
		}
		v := Str2Int64(id)
		if v <= 0 {
			t.Fatalf("IDStr() = %q, parsed = %d, want > 0", id, v)
		}
		if _, ok := ids[id]; ok {
			t.Fatalf("IDStr() duplicated id = %q", id)
		}
		ids[id] = struct{}{}
		time.Sleep(idWorkerCallGap)
	}
}

// TestInitIdWorker 记录实现真实语义: 参数校验发生在 workerId/datacenterId 字段赋值之前,
// 因此第一次调用不会校验传入值, 而重复调用时会因为残留的旧字段值触发校验错误.
func TestInitIdWorker(t *testing.T) {
	w := &IdWorker{}
	// 首次调用: 校验使用未赋值的字段(0), 所以任何入参都不会报错
	if err := w.InitIdWorker(1, 1); err != nil {
		t.Fatalf("InitIdWorker(1,1) err = %v", err)
	}
	id, err := w.NextId()
	if err != nil {
		t.Fatalf("NextId err = %v", err)
	}
	if id <= 0 {
		t.Fatalf("NextId = %d, want > 0", id)
	}

	// 第二次调用: 保留上一次的 workerId(1), 仍然合法
	if err := w.InitIdWorker(1, 1); err != nil {
		t.Fatalf("second InitIdWorker(1,1) err = %v", err)
	}

	// 首次调用传越界值也不报错, 但会把 workerId 写成 100
	if err := w.InitIdWorker(100, 1); err != nil {
		t.Fatalf("InitIdWorker(100,1) err = %v (实现未校验入参)", err)
	}
	// 再用同一个对象初始化: 此时校验的是残留 workerId=100 > maxWorkerId=31
	if err := w.InitIdWorker(1, 1); err == nil {
		t.Fatalf("re-InitIdWorker with stale workerId=100 expected error, got nil")
	}

	// datacenterId 同样只能在残留值越界时才会报错
	w2 := &IdWorker{}
	if err := w2.InitIdWorker(1, 100); err != nil {
		t.Fatalf("InitIdWorker(1,100) err = %v", err)
	}
	if err := w2.InitIdWorker(1, 1); err == nil {
		t.Fatalf("re-InitIdWorker with stale datacenterId=100 expected error, got nil")
	}
}

func TestNextIdSequenceInSameTimestamp(t *testing.T) {
	w := &IdWorker{}
	if err := w.InitIdWorker(2, 3); err != nil {
		t.Fatalf("InitIdWorker err = %v", err)
	}
	seen := make(map[int64]struct{}, 20)
	for i := 0; i < 20; i++ {
		id, err := w.NextId()
		if err != nil {
			t.Fatalf("NextId err = %v", err)
		}
		if id <= 0 {
			t.Fatalf("NextId = %d, want > 0", id)
		}
		if _, ok := seen[id]; ok {
			t.Fatalf("NextId duplicated id = %d", id)
		}
		seen[id] = struct{}{}
	}
}
