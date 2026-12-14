package grpc

import "testing"

// TestNewEtcdCli 只验证对象构造与默认参数, 不连接 etcd.
// 注意 NewEtcdCli 采用包级 sync.Once 单列, 第一次调用的地址会被保存.
func TestNewEtcdCli(t *testing.T) {
	cli := NewEtcdCli([]string{"127.0.0.1:2379", "127.0.0.2:2379"})
	if cli == nil {
		t.Fatalf("NewEtcdCli returned nil")
	}
	if cli.ttl != 3 {
		t.Fatalf("ttl = %d, want 3", cli.ttl)
	}
	if cli.connTimeOut != 5 {
		t.Fatalf("connTimeOut = %d, want 5", cli.connTimeOut)
	}
	if len(cli.EtcdAddr) != 2 || cli.EtcdAddr[0] != "127.0.0.1:2379" {
		t.Fatalf("EtcdAddr = %v", cli.EtcdAddr)
	}
	if etcdConn != cli {
		t.Fatalf("etcdConn should be the singleton instance")
	}

	// 单列: 再次调用返回同一对象, 地址不会被覆盖
	again := NewEtcdCli([]string{"127.0.0.3:2379"})
	if again != cli {
		t.Fatalf("NewEtcdCli should return singleton")
	}
	if len(again.EtcdAddr) != 2 || again.EtcdAddr[0] != "127.0.0.1:2379" {
		t.Fatalf("singleton EtcdAddr = %v, want unchanged", again.EtcdAddr)
	}
}

func TestEtcdSetters(t *testing.T) {
	cli := &EtcdCli{}
	if got := cli.SetTTl(10); got != cli || cli.ttl != 10 {
		t.Fatalf("SetTTl chain/result err: %+v", cli)
	}
	if got := cli.SetConnTimeOut(7); got != cli || cli.connTimeOut != 7 {
		t.Fatalf("SetConnTimeOut chain/result err: %+v", cli)
	}
}

func TestEtcdConnEmptyAddr(t *testing.T) {
	cli := &EtcdCli{}
	res, err := cli.Conn()
	if err == nil {
		t.Fatalf("Conn with empty EtcdAddr expected error, got nil")
	}
	if res != cli {
		t.Fatalf("Conn should return receiver")
	}
	if res.cli != nil {
		t.Fatalf("cli should stay nil when addr is empty")
	}
}

// TestEtcdSkip 说明: Register/UnRegister/Get/GetMinKey/GetRandKey/Delete 等
// 都需要真实 etcd 服务, 本环境不可达, 因此不做调用测试.
func TestEtcdSkip(t *testing.T) {
	t.Skip("etcd-dependent methods (Register/Get/GetMinKey/GetRandKey/Delete...) need a reachable etcd cluster; skipped")
}
