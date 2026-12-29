package streamproxy

import (
	"errors"
	"net"
	"net/http"
	"syscall"
	"time"
)

// errBlockedAddress 表示目标解析到内网/回环/保留地址，拨号层直接拒绝。
var errBlockedAddress = errors.New("streamproxy: 目标地址不允许")

// newSafeTransport 构造带 SSRF 拨号防护的上游传输层。
//
// 每次拨号前对实际要连的 IP 做校验（Control 在 DNS 解析之后、真正建立连接之前被调用），
// 因此域名解析到内网同样会被拦，也能挡住简单的 DNS rebinding。
// 不走环境变量代理：代理只应该直连源站。
func newSafeTransport() *http.Transport {
	dialer := &net.Dialer{
		Timeout:   8 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return errBlockedAddress
			}
			ip := net.ParseIP(host)
			if ip == nil || !isPublicIP(ip) {
				return errBlockedAddress
			}
			return nil
		},
	}
	return &http.Transport{
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   8 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
}

// isPublicIP 报告一个 IP 是否可作为公网源站访问（排除回环、内网、保留、组播等）。
func isPublicIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		switch {
		case v4[0] == 0: // 0.0.0.0/8
			return false
		case v4[0] >= 240: // 240.0.0.0/4 保留 + 255.255.255.255
			return false
		case v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127: // 100.64.0.0/10 CGNAT
			return false
		case v4[0] == 192 && v4[1] == 0 && v4[2] == 0: // 192.0.0.0/24 IETF 协议分配
			return false
		case v4[0] == 192 && v4[1] == 0 && v4[2] == 2: // 192.0.2.0/24 文档
			return false
		case v4[0] == 198 && (v4[1] == 18 || v4[1] == 19): // 198.18.0.0/15 基准测试
			return false
		case v4[0] == 198 && v4[1] == 51 && v4[2] == 100: // 198.51.100.0/24 文档
			return false
		case v4[0] == 203 && v4[1] == 0 && v4[2] == 113: // 203.0.113.0/24 文档
			return false
		}
	}
	return true
}
