package main

import "C"

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---- SOCKS5 Constants ----

const (
	socksVersion           = 0x05
	socksAuthNone          = 0x00
	socksAuthUserPass      = 0x02
	socksAuthNoAcceptable  = 0xFF
	socksCmdConnect        = 0x01
	socksAddrIPv4          = 0x01
	socksAddrDomain        = 0x03
	socksAddrIPv6          = 0x04
	socksReplySucceeded    = 0x00
	socksReplyGeneralFail  = 0x01
	socksReplyCmdNotSupport = 0x07
	socksReplyAddrNotSupport = 0x08
)

var errSOCKSAddressTypeNotSupported = errors.New("socks address type not supported")

// ---- SOCKS5 Address Reading ----

func readSOCKSAddress(r io.Reader, atyp byte) (string, error) {
	var host string
	switch atyp {
	case socksAddrIPv4:
		ip := make([]byte, 4)
		if _, err := io.ReadFull(r, ip); err != nil {
			return "", err
		}
		host = net.IP(ip).String()
	case socksAddrDomain:
		size := make([]byte, 1)
		if _, err := io.ReadFull(r, size); err != nil {
			return "", err
		}
		name := make([]byte, int(size[0]))
		if _, err := io.ReadFull(r, name); err != nil {
			return "", err
		}
		host = string(name)
	case socksAddrIPv6:
		ip := make([]byte, 16)
		if _, err := io.ReadFull(r, ip); err != nil {
			return "", err
		}
		host = net.IP(ip).String()
	default:
		return "", errSOCKSAddressTypeNotSupported
	}
	portBuf := make([]byte, 2)
	if _, err := io.ReadFull(r, portBuf); err != nil {
		return "", err
	}
	port := int(portBuf[0])<<8 | int(portBuf[1])
	return net.JoinHostPort(host, strconv.Itoa(port)), nil
}

// ---- SOCKS5 Reply ----

func sendSOCKSReply(conn net.Conn, code byte) error {
	_, err := conn.Write([]byte{socksVersion, code, 0x00, socksAddrIPv4, 0, 0, 0, 0, 0, 0})
	return err
}

// ---- Method Support Check ----

func socksMethodSupported(methods []byte, method byte) bool {
	for _, m := range methods {
		if m == method {
			return true
		}
	}
	return false
}

// ---- Relay Bidirectional ----

func relayBidirectional(left, right net.Conn) error {
	errc := make(chan error, 2)
	go func() {
		_, err := io.Copy(left, right)
		errc <- err
	}()
	go func() {
		_, err := io.Copy(right, left)
		errc <- err
	}()

	err := <-errc
	_ = left.Close()
	_ = right.Close()

	if err != nil && !errors.Is(err, io.EOF) && !isClosedConnError(err) {
		return err
	}
	return nil
}

func isClosedConnError(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "use of closed network connection")
}

// ---- Proxy Manager ----

type ProxyManager struct {
	mu       sync.Mutex
	running  bool
	listener net.Listener
	ctx      context.Context
	cancel   context.CancelFunc
	port     int
}

func NewProxyManager() *ProxyManager {
	return &ProxyManager{
		running: false,
		port:    1082,
	}
}

func (m *ProxyManager) SetPort(port int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.port = port
}

func (m *ProxyManager) GetStatus() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running {
		return fmt.Sprintf("running:0.0.0.0:%d", m.port)
	}
	return "stopped"
}

func (m *ProxyManager) Start(port int) *C.char {
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return C.CString("already running")
	}
	m.port = port
	m.ctx, m.cancel = context.WithCancel(context.Background())

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		m.cancel()
		m.mu.Unlock()
		return C.CString(fmt.Sprintf("failed to listen: %v", err))
	}

	m.listener = ln
	m.running = true
	m.mu.Unlock()

	// Start accepting connections in background
	go m.serveLoop()

	return C.CString("started")
}

func (m *ProxyManager) Stop() *C.char {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.running {
		return C.CString("not running")
	}

	if m.cancel != nil {
		m.cancel()
	}
	if m.listener != nil {
		_ = m.listener.Close()
	}
	m.running = false
	m.listener = nil

	return C.CString("stopped")
}

func (m *ProxyManager) serveLoop() {
	for {
		conn, err := m.listener.Accept()
		if err != nil {
			select {
			case <-m.ctx.Done():
				return
			default:
				log.Printf("SOCKS5 accept failed: %v", err)
				continue
			}
		}
		go m.handleConn(conn)
	}
}

func (m *ProxyManager) handleConn(conn net.Conn) {
	defer conn.Close()

	// Perform SOCKS5 handshake
	if err := m.performHandshake(conn); err != nil {
		log.Printf("SOCKS5 handshake failed: %v", err)
		return
	}

	// Read connect request
	cmd, target, err := m.readRequest(conn)
	if err != nil {
		if errors.Is(err, errSOCKSAddressTypeNotSupported) {
			_ = sendSOCKSReply(conn, socksReplyAddrNotSupport)
		} else {
			_ = sendSOCKSReply(conn, socksReplyGeneralFail)
		}
		log.Printf("SOCKS5 read request failed: %v", err)
		return
	}

	if cmd != socksCmdConnect {
		_ = sendSOCKSReply(conn, socksReplyCmdNotSupport)
		log.Printf("SOCKS5 unsupported command: %d", cmd)
		return
	}

	// Connect to Baidu tunnel
	targetConn, err := dialBaiduTunnel(target)
	if err != nil {
		_ = sendSOCKSReply(conn, socksReplyGeneralFail)
		log.Printf("Baidu tunnel dial failed: %v", err)
		return
	}
	defer targetConn.Close()

	// Send success reply
	if err := sendSOCKSReply(conn, socksReplySucceeded); err != nil {
		log.Printf("send SOCKS reply failed: %v", err)
		return
	}

	// Relay traffic
	if err := relayBidirectional(conn, targetConn); err != nil {
		log.Printf("relay failed: %v", err)
	}
}

func (m *ProxyManager) performHandshake(conn net.Conn) error {
	// Read handshake header
	head := make([]byte, 2)
	if _, err := io.ReadFull(conn, head); err != nil {
		return fmt.Errorf("read handshake header: %w", err)
	}
	if head[0] != socksVersion {
		return fmt.Errorf("unsupported socks version: %d", head[0])
	}

	// Read methods
	methods := make([]byte, int(head[1]))
	if _, err := io.ReadFull(conn, methods); err != nil {
		return fmt.Errorf("read methods: %w", err)
	}

	// We support NO auth only
	method := byte(socksAuthNone)
	if !socksMethodSupported(methods, socksAuthNone) {
		method = socksAuthNoAcceptable
	}

	// Send method selection
	if _, err := conn.Write([]byte{socksVersion, method}); err != nil {
		return fmt.Errorf("write method reply: %w", err)
	}

	if method == socksAuthNoAcceptable {
		return errors.New("client does not support required auth method")
	}

	return nil
}

func (m *ProxyManager) readRequest(conn net.Conn) (byte, string, error) {
	head := make([]byte, 4)
	if _, err := io.ReadFull(conn, head); err != nil {
		return 0, "", fmt.Errorf("read request header: %w", err)
	}
	if head[0] != socksVersion {
		return 0, "", fmt.Errorf("unsupported socks version: %d", head[0])
	}
	target, err := readSOCKSAddress(conn, head[3])
	if err != nil {
		return 0, "", err
	}
	return head[1], target, nil
}

// ---- Tunnel Connection ----

func dialBaiduTunnel(targetAddr string) (net.Conn, error) {
	// Use global variable (can be set via JNI setProxyHost)
	const baiduProxyPort = "443"

	proxyAddr := net.JoinHostPort(baiduProxyHost, baiduProxyPort)

	conn, err := net.DialTimeout("tcp", proxyAddr, 10*time.Second)
	if err != nil {
		return nil, fmt.Errorf("connect baidu node: %w", err)
	}

	// Parse target address
	host, port, err := net.SplitHostPort(targetAddr)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("invalid target: %w", err)
	}

	// Build CONNECT request with Baidu-specific headers
	req := fmt.Sprintf(
		"CONNECT %s:%s HTTP/1.1\r\nHost: sptest.baidu.com\r\nX-T5-Auth: 482857715\r\nUser-Agent: okhttp/3.11.0 Dalvik/2.1.0 (Linux; Build/RKQ1.200826.002) baiduboxapp/11.0.5.12 (Baidu; P1 11)\r\nProxy-Connection: keep-alive\r\nConnection: keep-alive\r\n\r\n",
		host, port,
	)

	if _, err := io.WriteString(conn, req); err != nil {
		conn.Close()
		return nil, fmt.Errorf("write CONNECT: %w", err)
	}

	// Read response
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("read CONNECT response: %w", err)
	}
	_ = resp.Body.Close()

	if resp.StatusCode != 200 {
		conn.Close()
		return nil, fmt.Errorf("CONNECT failed: %s", resp.Status)
	}

	return conn, nil
}