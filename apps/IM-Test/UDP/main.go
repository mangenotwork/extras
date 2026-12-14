package main

import (
	"encoding/json"
	"github.com/mangenotwork/extras/common/logger"
	"github.com/mangenotwork/extras/common/utils"
	gt "github.com/mangenotwork/gathertool"
	"net"
	"os"
	"strconv"
	"time"
)

/*
	测试 UDP 的 client

*/

var token = ""

func main() {
	client := gt.NewUdpClient()
	client.Run(resolveHost(envOr("IM_UDP_HOST", "192.168.0.9")), envInt("IM_UDP_PORT", 29124), r, w)
}

// resolveHost gathertool 的 UdpClient 只接受 IP, 这里兼容容器内的域名
func resolveHost(host string) string {
	if ip := net.ParseIP(host); ip != nil {
		return host
	}
	if addrs, err := net.LookupHost(host); err == nil && len(addrs) > 0 {
		return addrs[0]
	}
	return host
}

func r(client *gt.UdpClient, data []byte) {
	logger.Debug(string(data))

	cmdData := &CmdData{}
	jsonErr := json.Unmarshal(data, &cmdData)
	if jsonErr != nil {
		logger.Debug(jsonErr)
		return
	}

	// 下发了token, 就需要存储下来
	if cmdData.Cmd == "Token" {
		token = utils.Any2String(cmdData.Data)
		logger.Debug(token)
	}

	time.Sleep(2 * time.Second)
	_, err := client.Send([]byte(`{
			"cmd":"Hello",
			"token":"` + token + `"
		}`))
	logger.Debug(err)
}

func w(client *gt.UdpClient) {
	logger.Debug("send login")
	go func() {
		_, err := client.Send([]byte(`{
			"cmd":"Login",
			"data":{
				"account":"a11",
				"password":"123456",
				"device":"1",
				"source":"windows"
			}
		}`))
		logger.Error(err)
	}()
}

type CmdData struct {
	Cmd   string      `json:"cmd"`
	Data  interface{} `json:"data"` // obj
	Msg   string      `json:"msg"`
	Code  int         `json:"code"`
	Token string      `json:"token"`
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}
