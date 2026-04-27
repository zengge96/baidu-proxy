# baidu-proxy

Baidu SOCKS5 Proxy for Windows - Go implementation

## Description

A SOCKS5 proxy server that forwards traffic through Baidu's proxy server. Used by v2rayN to chain proxy connections.

## Usage

```bash
# Start with default settings
baidu_proxy.exe

# Custom host and port
baidu_proxy.exe --host cloudnproxy.baidu.com --port 1082
```

## Command Line Options

| Flag | Default | Description |
|------|---------|-------------|
| --host | cloudnproxy.baidu.com | Baidu proxy server address |
| --port | 1082 | SOCKS5 proxy listen port |

## Build

```bash
go build -o baidu_proxy.exe
```

## License

MIT