//go:build !windows

package sysutil

import (
	"os"
	"syscall"
)

// ExitSignals 返回需要监听的退出信号列表(非 Windows 平台)
func ExitSignals() []os.Signal {
	return []os.Signal{syscall.SIGTERM, syscall.SIGINT, syscall.SIGKILL, syscall.SIGHUP, syscall.SIGQUIT}
}

// ExitCode 将捕获到的信号转换为进程退出码
func ExitCode(s os.Signal) int {
	if i, ok := s.(syscall.Signal); ok {
		return int(i)
	}
	return 0
}

// KillProcess 强制结束指定进程
func KillProcess(pid int) error {
	return syscall.Kill(pid, syscall.SIGKILL)
}

// OpenFileLimit 将文件句柄软限制提升到硬限制, 返回 (当前值, 硬限制值)
func OpenFileLimit() (cur, max uint64, err error) {
	var rLimit syscall.Rlimit
	if err = syscall.Getrlimit(syscall.RLIMIT_NOFILE, &rLimit); err != nil {
		return 0, 0, err
	}
	cur, max = uint64(rLimit.Cur), uint64(rLimit.Max)
	if cur < max {
		rLimit.Cur = rLimit.Max
		if e := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &rLimit); e != nil {
			err = e
		}
	}
	return cur, max, err
}
