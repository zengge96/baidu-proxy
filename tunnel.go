package main

import (
	"C"
	"log"
	"unsafe"
)

var manager *ProxyManager
var baiduProxyHost string = "cloudnproxy.baidu.com"

//export proxyStart
func proxyStart() *C.char {
	if manager == nil {
		manager = NewProxyManager()
	}
	return manager.Start(1082)
}

//export proxyStop
func proxyStop() *C.char {
	if manager == nil {
		return C.CString("not running")
	}
	return manager.Stop()
}

//export proxyStatus
func proxyStatus() *C.char {
	if manager == nil {
		return C.CString("stopped")
	}
	return C.CString(manager.GetStatus())
}

// Keep reference to avoid GC
var _ = unsafe.Pointer(nil)

func main() {}
// SetBaiduProxyHost sets the Baidu proxy host address
//export setProxyHost
func setProxyHost(host *C.char) {
    if host != nil {
        baiduProxyHost = C.GoString(host)
        log.Printf("Set Baidu proxy host to: %s", baiduProxyHost)
    }
}
