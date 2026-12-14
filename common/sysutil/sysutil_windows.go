//go:build windows

package sysutil

import (
	"os"
)

// ExitSignals 返回需要监听的退出信号列表(Windows 平台)
func ExitSignals() []os.Signal {
	return []os.Signal{os.Interrupt}
}

// ExitCode 将捕获到的信号转换为进程退出码
func ExitCode(s os.Signal) int {
	return 0
}

// KillProcess 强制结束指定进程
func KillProcess(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Kill()
}

// OpenFileLimit Windows 没有 rlimit, 返回一个安全的默认连接数
func OpenFileLimit() (cur, max uint64, err error) {
	return 10240, 10240, nil
}
