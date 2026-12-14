package logger

import (
	"io/ioutil"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mangenotwork/extras/common/conf"
)

// resetLoggerState 清理 logger 包的全局状态, 保证各测试互不影响.
func resetLoggerState(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		closeOutFile()
		if std.outServiceConn != nil {
			_ = std.outServiceConn.Close()
		}
		std.outServiceConn = nil
		std.terminal = true
		std.outFile = false
		std.outService = false
		std.outServiceIp = ""
		std.outServicePort = 0
		std.outServiceLevel = []int{3, 4, 5}
		std.appName = ""
	})
}

func closeOutFile() {
	if std.outFileWriter != nil {
		_ = std.outFileWriter.Close()
		std.outFileWriter = nil
	}
}

// waitFileContains 轮询等待文件出现全部标记(logger 用 goroutine 异步写文件).
func waitFileContains(t *testing.T, path string, markers ...string) string {
	t.Helper()
	var data []byte
	deadline := time.Now().Add(3 * time.Second)
	for {
		var err error
		data, err = ioutil.ReadFile(path)
		if err == nil {
			s := string(data)
			ok := true
			for _, m := range markers {
				if !strings.Contains(s, m) {
					ok = false
					break
				}
			}
			if ok {
				return s
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("waitFileContains(%q) timeout, markers=%v, content=%q", path, markers, string(data))
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func logFileName(name string) string {
	return name + time.Now().Format("-20060102") + ".log"
}

func TestSetAppName(t *testing.T) {
	resetLoggerState(t)
	SetAppName("app-name")
	if std.appName != "app-name" {
		t.Fatalf("std.appName = %q, want app-name", std.appName)
	}
}

// TestLogFileOutput 验证所有级别都写入文件, 且内容包含级别字符串与参数
func TestLogFileOutput(t *testing.T) {
	resetLoggerState(t)
	dir := t.TempDir()
	t.Chdir(dir)

	SetAppName("unit")
	SetLogFile("unit")
	t.Cleanup(closeOutFile)

	if !std.outFile || std.outFileWriter == nil {
		t.Fatalf("SetLogFile did not enable file output: outFile=%v writer=%v", std.outFile, std.outFileWriter)
	}
	filePath := logFileName("unit")

	Info("marker-info")
	Infof("marker-infof-%d", 1)
	InfoTimes(2, "marker-infotimes")
	Debug("marker-debug")
	Debugf("marker-debugf-%d", 2)
	DebugTimes(2, "marker-debugtimes")
	Warn("marker-warn")
	Warnf("marker-warnf-%d", 3)
	WarnTimes(2, "marker-warntimes")
	Error("marker-error")
	Errorf("marker-errorf-%d", 4)
	ErrorTimes(2, "marker-errortimes")

	content := waitFileContains(t, filePath,
		"marker-info", "marker-infof-1", "marker-infotimes",
		"marker-debug", "marker-debugf-2", "marker-debugtimes",
		"marker-warn", "marker-warnf-3", "marker-warntimes",
		"marker-error", "marker-errorf-4", "marker-errortimes",
	)

	// 每行日志都包含对应级别名
	for _, level := range []string{"Info  ", "Debug ", "Warn  ", "Error "} {
		if !strings.Contains(content, level) {
			t.Errorf("log file does not contain level %q; content=%s", level, content)
		}
	}
	if !strings.Contains(content, " : ") {
		t.Errorf("log file missing args separator; content=%s", content)
	}
}

// TestPanicLevel Panic 既写日志又会 panic
func TestPanicLevel(t *testing.T) {
	resetLoggerState(t)
	dir := t.TempDir()
	t.Chdir(dir)
	SetAppName("unit")
	SetLogFile("unit")
	t.Cleanup(closeOutFile)
	filePath := logFileName("unit")

	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatalf("Panic() should panic")
			}
		}()
		Panic("marker-panic")
	}()

	content := waitFileContains(t, filePath, "marker-panic", "Panic ")
	if !strings.Contains(content, "marker-panic") {
		t.Fatalf("panic log not written, content=%s", content)
	}
}

// TestPanicfLevel Panicf 格式化写日志并 panic
func TestPanicfLevel(t *testing.T) {
	resetLoggerState(t)
	dir := t.TempDir()
	t.Chdir(dir)
	SetAppName("unit")
	SetLogFile("unit")
	t.Cleanup(closeOutFile)
	filePath := logFileName("unit")

	func() {
		defer func() {
			r := recover()
			if r == nil {
				t.Fatalf("Panicf() should panic")
			}
			msg, ok := r.(string)
			if !ok || !strings.Contains(msg, "marker-panicf-42") {
				t.Fatalf("Panicf panic value = %v, want formatted message", r)
			}
		}()
		Panicf("marker-panicf-%d", 42)
	}()

	waitFileContains(t, filePath, "marker-panicf-42", "Panic ")
}

func TestDisableTerminal(t *testing.T) {
	resetLoggerState(t)
	dir := t.TempDir()
	t.Chdir(dir)
	SetAppName("unit")
	SetLogFile("unit")
	t.Cleanup(closeOutFile)
	filePath := logFileName("unit")

	DisableTerminal()
	if std.terminal {
		t.Fatalf("std.terminal = true after DisableTerminal")
	}

	// 用管道替换 os.Stdout, 断言关闭终端输出后 stdout 没有该标记
	oldStdout := os.Stdout
	rp, wp, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe err = %v", err)
	}
	os.Stdout = wp
	Info("marker-no-stdout")
	os.Stdout = oldStdout
	_ = wp.Close()
	captured, _ := ioutil.ReadAll(rp)
	_ = rp.Close()
	if strings.Contains(string(captured), "marker-no-stdout") {
		t.Fatalf("stdout should not contain log after DisableTerminal, got %q", string(captured))
	}

	// 文件仍然有输出
	waitFileContains(t, filePath, "marker-no-stdout")
}

// TestTerminalOutput 终端开启时日志写到 stdout
func TestTerminalOutput(t *testing.T) {
	resetLoggerState(t)
	oldStdout := os.Stdout
	rp, wp, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe err = %v", err)
	}
	os.Stdout = wp
	Info("marker-stdout")
	os.Stdout = oldStdout
	_ = wp.Close()
	captured, _ := ioutil.ReadAll(rp)
	_ = rp.Close()
	if !strings.Contains(string(captured), "marker-stdout") {
		t.Fatalf("stdout should contain log, got %q", string(captured))
	}
	if !strings.Contains(string(captured), "Info  ") {
		t.Fatalf("stdout log missing level, got %q", string(captured))
	}
}

// readUDPMessage 在超时时间内读取一条包含 sub 的 UDP 消息.
func readUDPMessage(t *testing.T, laddr *net.UDPConn, sub string, timeout time.Duration) []byte {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if err := laddr.SetReadDeadline(deadline); err != nil {
			t.Fatalf("SetReadDeadline err = %v", err)
		}
		buf := make([]byte, 4096)
		n, _, err := laddr.ReadFromUDP(buf)
		if err != nil {
			t.Fatalf("read udp log service timeout, want contains %q", sub)
		}
		msg := buf[:n]
		if strings.Contains(string(msg), sub) {
			return msg
		}
		if time.Now().After(deadline) {
			t.Fatalf("read udp log service timeout, want contains %q", sub)
		}
	}
}

// TestSetOutService 用本地 UDP 端口验证日志服务消息格式
func TestSetOutService(t *testing.T) {
	resetLoggerState(t)
	laddr, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("listen udp err = %v", err)
	}
	t.Cleanup(func() { _ = laddr.Close() })
	port := laddr.LocalAddr().(*net.UDPAddr).Port

	SetAppName("unit")
	SetOutServiceInfo2Panic()
	SetOutService("127.0.0.1", port)
	if !std.outService || std.outServiceConn == nil {
		t.Fatalf("SetOutService failed: outService=%v conn=%v", std.outService, std.outServiceConn)
	}

	// level=Warn -> 前缀 "1" + appName + "|"
	Warn("marker-udp-warn")
	msg := readUDPMessage(t, laddr, "marker-udp-warn", 2*time.Second)
	if !strings.HasPrefix(string(msg), "1unit|") {
		t.Fatalf("udp warn message = %q, want prefix 1unit|", string(msg))
	}
	if !strings.Contains(string(msg), "Warn  ") {
		t.Fatalf("udp warn message = %q, want level Warn", string(msg))
	}

	// logger.Http 方法: 前缀 "2" + appName + "#" + unix + "#"
	std.Http("marker-http-log#200")
	msg = readUDPMessage(t, laddr, "marker-http-log", 2*time.Second)
	s := string(msg)
	if !strings.HasPrefix(s, "2unit#") {
		t.Fatalf("http log message = %q, want prefix 2unit#", s)
	}
	parts := strings.SplitN(s, "#", 3)
	if len(parts) != 3 {
		t.Fatalf("http log message = %q, want 3 # separated parts", s)
	}
	if _, err := strconv.ParseInt(parts[1], 10, 64); err != nil {
		t.Fatalf("http log message timestamp invalid: %q (%v)", parts[1], err)
	}
	if parts[2] != "marker-http-log#200" {
		t.Fatalf("http log payload = %q", parts[2])
	}

	// logger.Grpc 方法: 前缀 "3" + appName + "#" + unix + "#"
	std.Grpc("marker-grpc-log#ok")
	msg = readUDPMessage(t, laddr, "marker-grpc-log", 2*time.Second)
	if !strings.HasPrefix(string(msg), "3unit#") {
		t.Fatalf("grpc log message = %q, want prefix 3unit#", string(msg))
	}

	// 导出函数 Http/Grpc 走 goroutine, 也应发送
	Http("marker-http-fn#x", false)
	msg = readUDPMessage(t, laddr, "marker-http-fn", 2*time.Second)
	if !strings.HasPrefix(string(msg), "2unit#") {
		t.Fatalf("Http() message = %q, want prefix 2unit#", string(msg))
	}
	Grpc("marker-grpc-fn#x", false)
	msg = readUDPMessage(t, laddr, "marker-grpc-fn", 2*time.Second)
	if !strings.HasPrefix(string(msg), "3unit#") {
		t.Fatalf("Grpc() message = %q, want prefix 3unit#", string(msg))
	}
}

func TestSetOutServiceLevels(t *testing.T) {
	resetLoggerState(t)
	SetOutServiceWarn2Panic()
	if len(std.outServiceLevel) != 3 || std.outServiceLevel[0] != 3 || std.outServiceLevel[2] != 5 {
		t.Fatalf("SetOutServiceWarn2Panic levels = %v, want [3 4 5]", std.outServiceLevel)
	}
	SetOutServiceInfo2Panic()
	if len(std.outServiceLevel) != 5 || std.outServiceLevel[0] != 1 || std.outServiceLevel[4] != 5 {
		t.Fatalf("SetOutServiceInfo2Panic levels = %v, want [1 2 3 4 5]", std.outServiceLevel)
	}
}

// TestHttpGrpcWithoutService 未配置 logServer 时不 panic
func TestHttpGrpcWithoutService(t *testing.T) {
	resetLoggerState(t)
	Http("a#b", false)
	Grpc("c#d", false)
	std.Http("e#f")
	std.Grpc("g#h")
	Http("shown#1", true)
	Grpc("shown#2", true)
	time.Sleep(30 * time.Millisecond)
}

func TestLevelMap(t *testing.T) {
	want := map[Level]string{
		1: "Info  ",
		2: "Debug ",
		3: "Warn  ",
		4: "Error ",
		5: "Panic ",
	}
	for k, v := range want {
		if got := LevelMap[k]; got != v {
			t.Errorf("LevelMap[%d] = %q, want %q", k, got, v)
		}
	}
}

// TestInitLoggerWithoutLogCentre 未配置 logCentre 时 InitLogger 不做任何事
func TestInitLoggerWithoutLogCentre(t *testing.T) {
	resetLoggerState(t)
	oldApp, oldCentre := conf.Arg.App, conf.Arg.LogCentre
	t.Cleanup(func() {
		conf.Arg.App = oldApp
		conf.Arg.LogCentre = oldCentre
	})
	conf.Arg.App = nil
	conf.Arg.LogCentre = nil
	InitLogger()
	if std.outService {
		t.Fatalf("outService should stay false when LogCentre is nil")
	}
}

// TestInitLoggerWithLogCentre 配置 logCentre 后 InitLogger 设置 appName 与 UDP 日志服务
func TestInitLoggerWithLogCentre(t *testing.T) {
	resetLoggerState(t)
	laddr, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("listen udp err = %v", err)
	}
	t.Cleanup(func() { _ = laddr.Close() })
	port := laddr.LocalAddr().(*net.UDPAddr).Port

	oldApp, oldCentre := conf.Arg.App, conf.Arg.LogCentre
	t.Cleanup(func() {
		conf.Arg.App = oldApp
		conf.Arg.LogCentre = oldCentre
	})
	conf.Arg.App = &conf.App{Name: "init-logger-app"}
	conf.Arg.LogCentre = &conf.LogCentre{Host: "127.0.0.1", Port: port}
	InitLogger()

	if std.appName != "init-logger-app" {
		t.Fatalf("std.appName = %q, want init-logger-app", std.appName)
	}
	if !std.outService || std.outServiceConn == nil {
		t.Fatalf("InitLogger did not enable out service")
	}
	if len(std.outServiceLevel) != 5 {
		t.Fatalf("InitLogger levels = %v, want 5 levels", std.outServiceLevel)
	}

	// 实际发送一条 Info 日志到本地 UDP 端口
	Info("marker-init-logger")
	msg := readUDPMessage(t, laddr, "marker-init-logger", 2*time.Second)
	if !strings.HasPrefix(string(msg), "1init-logger-app|") {
		t.Fatalf("init logger message = %q, want prefix 1init-logger-app|", string(msg))
	}
}

// TestInitLoggerNilAppPanics logCentre 存在但 app 未配置时 InitLogger 会 panic
func TestInitLoggerNilAppPanics(t *testing.T) {
	resetLoggerState(t)
	oldApp, oldCentre := conf.Arg.App, conf.Arg.LogCentre
	t.Cleanup(func() {
		conf.Arg.App = oldApp
		conf.Arg.LogCentre = oldCentre
	})
	conf.Arg.App = nil
	conf.Arg.LogCentre = &conf.LogCentre{Host: "127.0.0.1", Port: 12345}
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("InitLogger with nil App expected panic, got none")
		}
	}()
	InitLogger()
}

func TestInt642Str(t *testing.T) {
	if got := int642Str(1234567890123); got != "1234567890123" {
		t.Fatalf("int642Str = %q", got)
	}
	if got := int642Str(-1); got != "-1" {
		t.Fatalf("int642Str(-1) = %q", got)
	}
}

func TestInfoTimesFormat(t *testing.T) {
	resetLoggerState(t)
	dir := t.TempDir()
	t.Chdir(dir)
	SetAppName("unit")
	SetLogFile("unit")
	t.Cleanup(closeOutFile)
	filePath := logFileName("unit")

	// times 超出调用栈深度时 runtime.Caller 返回 ok=false, 日志仍应正常写入
	InfoTimes(10, "marker-times-10")
	content := waitFileContains(t, filePath, "marker-times-10")
	if !strings.Contains(content, " : marker-times-10") {
		t.Fatalf("InfoTimes log args not written, content=%s", content)
	}
}
