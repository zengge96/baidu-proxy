package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
)

var (
	proxyHost string
	proxyPort int
)

func main() {
	// 命令行参数
	flag.StringVar(&proxyHost, "host", "cloudnproxy.baidu.com", "Baidu proxy host")
	flag.IntVar(&proxyPort, "port", 1082, "SOCKS5 proxy port")
	flag.Parse()

	// 设置全局代理主机
	baiduProxyHost = proxyHost

	// 创建代理管理器
	pm := NewProxyManager()
	pm.SetPort(proxyPort)

	// 启动代理
	log.Printf("Starting Baidu SOCKS5 proxy on port %d, proxy host: %s", proxyPort, proxyHost)
	result := pm.Start(proxyPort)
	log.Printf("Start result: %s", result)

	// 等待退出信号
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	// 停止代理
	log.Println("Stopping Baidu SOCKS5 proxy...")
	pm.Stop()
	log.Println("Stopped")
}