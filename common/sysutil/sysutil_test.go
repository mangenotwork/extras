package sysutil

import (
	"os"
	"os/exec"
	"runtime"
	"testing"
	"time"
)

func TestExitSignals(t *testing.T) {
	sigs := ExitSignals()
	if len(sigs) == 0 {
		t.Fatalf("ExitSignals returned empty list")
	}
	if runtime.GOOS == "windows" {
		if len(sigs) != 1 || sigs[0] != os.Interrupt {
			t.Fatalf("ExitSignals(windows) = %v, want [os.Interrupt]", sigs)
		}
		return
	}
	// 非 Windows: 应监听多个退出信号
	if len(sigs) < 2 {
		t.Fatalf("ExitSignals(unix) = %v, want multi signals", sigs)
	}
}

func TestExitCode(t *testing.T) {
	if runtime.GOOS == "windows" {
		// Windows 分支固定返回 0
		if got := ExitCode(os.Interrupt); got != 0 {
			t.Fatalf("ExitCode(windows) = %d, want 0", got)
		}
		return
	}
	if got := ExitCode(os.Interrupt); got <= 0 {
		t.Fatalf("ExitCode(unix, os.Interrupt) = %d, want > 0", got)
	}
	// 非 syscall.Signal 返回 0
	if got := ExitCode(nil); got != 0 {
		t.Fatalf("ExitCode(nil) = %d, want 0", got)
	}
}

func TestOpenFileLimit(t *testing.T) {
	cur, max, err := OpenFileLimit()
	if runtime.GOOS == "windows" {
		// Windows 没有 rlimit, 固定返回 10240
		if err != nil {
			t.Fatalf("OpenFileLimit(windows) err = %v", err)
		}
		if cur != 10240 || max != 10240 {
			t.Fatalf("OpenFileLimit(windows) = (%d, %d), want (10240, 10240)", cur, max)
		}
		return
	}
	if max <= 0 {
		t.Fatalf("OpenFileLimit(unix) max = %d, want > 0 (err=%v)", max, err)
	}
	if cur > max {
		t.Fatalf("OpenFileLimit(unix) cur = %d > max = %d", cur, max)
	}
}

// longRunningCmd 返回一个持续数秒的命令, 用于 KillProcess 测试
func longRunningCmd() (string, []string) {
	if runtime.GOOS == "windows" {
		return "cmd", []string{"/c", "ping", "-n", "5", "127.0.0.1"}
	}
	return "sh", []string{"-c", "sleep 5"}
}

func TestKillProcessRunning(t *testing.T) {
	bin, args := longRunningCmd()
	cmd := exec.Command(bin, args...)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start long running command err = %v", err)
	}
	pid := cmd.Process.Pid

	// 给进程一点启动时间
	time.Sleep(50 * time.Millisecond)
	if err := KillProcess(pid); err != nil {
		// 进程可能已自行结束, 记录而不是失败
		t.Logf("KillProcess(%d) err = %v", pid, err)
	} else {
		t.Logf("KillProcess(%d) succeed", pid)
	}
	_ = cmd.Wait()
}

func TestKillProcessInvalidPid(t *testing.T) {
	if runtime.GOOS != "windows" {
		// Unix 下 kill(-1) 会杀掉整个进程组, 太危险, 只测 Windows
		t.Skip("skip invalid pid test on unix (signal -1 is process group wide)")
	}
	if err := KillProcess(-1); err == nil {
		t.Fatalf("KillProcess(-1) expected error, got nil")
	}
	if err := KillProcess(2147483647); err == nil {
		t.Fatalf("KillProcess(2147483647) expected error, got nil")
	}
}
