package main

import (
	"log"
	"net"
	"os"
	"strconv"
	"time"
)

func main() {
	host := envOr("PUSH_UDP_HOST", "127.0.0.1")
	sip := resolveIP(host)
	srcAddr := &net.UDPAddr{IP: net.IPv4zero, Port: 0}
	dstAddr := &net.UDPAddr{IP: sip, Port: envInt("PUSH_UDP_PORT", 1244)}
	conn, err := net.DialUDP("udp", srcAddr, dstAddr)
	if err != nil {
		log.Println(err)
	}
	defer conn.Close()

	go func() {
		data := make([]byte, 1024)
		for {
			n, remoteAddr, err := conn.ReadFromUDP(data)
			if err != nil {
				log.Printf("error during read: %s", err)
			}
			log.Printf("<%s> %s\n", remoteAddr, data[:n])
		}
	}()

	go func() {
		time.Sleep(1 * time.Second)
		_, _ = conn.Write([]byte(`
{
	"cmd":"Auth",
	"data":{
		"device":"123"
	}
}
`))

		//fmt.Printf("<%s>\n", conn.RemoteAddr())
	}()

	//for {
	//	time.Sleep(1*time.Second)
	//	_,_=conn.Write([]byte(`xt`))
	//}

	select {}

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

// resolveIP 兼容容器内的域名, 解析不到时返回 nil
func resolveIP(host string) net.IP {
	if ip := net.ParseIP(host); ip != nil {
		return ip
	}
	if addrs, err := net.LookupHost(host); err == nil && len(addrs) > 0 {
		return net.ParseIP(addrs[0])
	}
	return nil
}
