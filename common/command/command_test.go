package command

import (
	"os/exec"
	"runtime"
	"testing"
	"time"
)

// shellCmd 返回本机可用的 shell 与执行单条命令的参数前缀
func shellCmd() (string, []string) {
	if runtime.GOOS == "windows" {
		return "cmd", []string{"/c"}
	}
	return "sh", []string{"-c"}
}

func TestCmdEcho(t *testing.T) {
	bin, prefix := shellCmd()
	ok, err := Cmd(10*time.Second, bin, append(prefix, "echo", "hi")...)
	if err != nil {
		t.Fatalf("Cmd echo err = %v", err)
	}
	// Cmd 在命令结束后还会调用 KillProcess, 但整体仍返回 ok=true
	if !ok {
		t.Fatalf("Cmd echo ok = false, want true")
	}
}

func TestCmdNonZeroExit(t *testing.T) {
	if runtime.GOOS == "windows" {
		ok, err := Cmd(10*time.Second, "cmd", "/c", "exit", "3")
		if err == nil {
			t.Fatalf("Cmd exit 3 expected error, got nil")
		}
		if ok {
			t.Fatalf("Cmd exit 3 ok = true, want false")
		}
		return
	}
	ok, err := Cmd(10*time.Second, "sh", "-c", "exit 3")
	if err == nil {
		t.Fatalf("Cmd exit 3 expected error, got nil")
	}
	if ok {
		t.Fatalf("Cmd exit 3 ok = true, want false")
	}
}

func TestCmdStartError(t *testing.T) {
	ok, err := Cmd(10*time.Second, "definitely-not-a-command-xyz")
	if err == nil {
		t.Fatalf("Cmd(non-existent command) expected error, got nil")
	}
	if ok {
		t.Fatalf("Cmd(non-existent command) ok = true, want false")
	}
}

func TestCmdTimeOut(t *testing.T) {
	if runtime.GOOS == "windows" {
		// choice 等待 /t 秒, 用 200ms 超时必然被 CommandContext 杀掉
		if _, err := exec.LookPath("choice"); err != nil {
			t.Skipf("choice.exe not available: %v", err)
		}
		ok, err := Cmd(200*time.Millisecond, "choice", "/t", "6", "/d", "y")
		if err == nil {
			t.Fatalf("Cmd timeout expected error, got nil")
		}
		if ok {
			t.Fatalf("Cmd timeout ok = true, want false")
		}
		return
	}
	ok, err := Cmd(200*time.Millisecond, "sh", "-c", "sleep 5")
	if err == nil {
		t.Fatalf("Cmd timeout expected error, got nil")
	}
	if ok {
		t.Fatalf("Cmd timeout ok = true, want false")
	}
}

func TestNewCmd(t *testing.T) {
	bin, _ := shellCmd()
	sc := NewCmd(bin)
	if sc == nil {
		t.Fatalf("NewCmd returned nil")
	}
	if sc.Command != bin {
		t.Fatalf("Command = %q, want %q", sc.Command, bin)
	}
	if sc.OutString == nil || sc.End == nil {
		t.Fatalf("NewCmd should init channels")
	}
}

// drainSysCmd 消费 SysCmd 的输出与结束信号, 直到收到 End.
func drainSysCmd(sc *SysCmd) {
	for {
		select {
		case _, ok := <-sc.OutString:
			if !ok {
				return
			}
		case _, ok := <-sc.End:
			if !ok {
				return
			}
			return
		}
	}
}

func TestSysCmdRun(t *testing.T) {
	bin, prefix := shellCmd()
	sc := NewCmd(bin)
	done := make(chan struct{})
	// 必须先消费 OutString, 否则 Run 的 goroutine 会阻塞在无缓冲 channel 上
	go func() {
		drainSysCmd(sc)
		close(done)
	}()

	sc.Run(append(prefix, "echo", "hi")...)

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("SysCmd.Run did not finish in time")
	}
	if sc.Pid <= 0 {
		t.Logf("SysCmd.Pid = %d (命令已结束)", sc.Pid)
	}
	// 命令已结束后 Kill 关闭 channel, 不应 panic
	_ = sc.Kill()
}

// TestSysCmdListenerOut ListenerOut 消费输出, 主协程只等 End.
func TestSysCmdListenerOut(t *testing.T) {
	bin, prefix := shellCmd()
	sc := NewCmd(bin)
	sc.ListenerOut()
	sc.Run(append(prefix, "echo", "listener-out")...)

	select {
	case <-sc.End:
	case <-time.After(10 * time.Second):
		t.Fatalf("SysCmd.ListenerOut did not receive End in time")
	}
}

func TestSysCmdKillInvalidPid(t *testing.T) {
	bin, _ := shellCmd()
	sc := NewCmd(bin)
	sc.Pid = -1 // 非法 pid, KillProcess 应返回错误
	if err := sc.Kill(); err == nil {
		t.Fatalf("Kill with invalid pid expected error, got nil")
	}
}
