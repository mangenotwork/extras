package engine

import "testing"

// Gateway 的 engine 目前是空桩，StartHttp/StartJob 均为空实现，这里只做 smoke 调用。
func TestStartFunctionsNoop(t *testing.T) {
	StartJob()
	StartHttp()
}
