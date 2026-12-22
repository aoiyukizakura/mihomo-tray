// Package loopback normalizes a controller address to the local loopback
// endpoint used by the tray and classifies how the configured address listens.
package loopback

import (
	"net"
	"strconv"
	"strings"
)

const (
	// DefaultHost 是托盘访问本地 API 的固定地址。
	DefaultHost = "127.0.0.1"
	// DefaultPort 是未指定端口时使用的控制器端口。
	DefaultPort = 9090
)

// Exposure 是配置的 external-controller 对外暴露分类。
type Exposure string

const (
	ExposureLoopback  Exposure = "loopback"
	ExposureWildcard  Exposure = "wildcard"
	ExposureRemote    Exposure = "remote"
	ExposureUncertain Exposure = "uncertain"
)

// Normalize 返回只指向环回的 host:port，以及原始配置的暴露分类。
//
// 从不返回原始的非环回主机。无法可靠解析的输入回退到默认环回地址并标记
// ExposureUncertain，调用方应给出保守提示而不是尝试访问远端的控制器。
func Normalize(raw string) (string, Exposure) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return endpoint(DefaultHost, DefaultPort), ExposureLoopback
	}

	addr := raw
	lower := strings.ToLower(addr)
	switch {
	case strings.HasPrefix(lower, "http://"):
		addr = addr[len("http://"):]
	case strings.HasPrefix(lower, "https://"):
		addr = addr[len("https://"):]
	case strings.Contains(addr, "://"):
		return endpoint(DefaultHost, DefaultPort), ExposureUncertain
	}
	if addr == "" || strings.ContainsAny(addr, "/\\@?#\t\r\n ") {
		return endpoint(DefaultHost, DefaultPort), ExposureUncertain
	}

	// 只写数字时沿用旧容错：视作只指定端口，等同于 :port。
	if port, err := strconv.Atoi(addr); err == nil {
		if validPort(port) {
			return endpoint(DefaultHost, port), ExposureWildcard
		}
		return endpoint(DefaultHost, DefaultPort), ExposureUncertain
	}

	host, portStr := addr, ""
	if strings.HasPrefix(addr, "[") && strings.HasSuffix(addr, "]") {
		host = addr[1 : len(addr)-1]
		if net.ParseIP(host) == nil {
			return endpoint(DefaultHost, DefaultPort), ExposureUncertain
		}
	} else if ip := net.ParseIP(addr); ip != nil && strings.Contains(addr, ":") {
		// 裸 IPv6 地址（::、::1 等）没有独立端口，使用默认端口。
		host = addr
	} else {
		var err error
		host, portStr, err = net.SplitHostPort(addr)
		if err != nil {
			if strings.ContainsAny(addr, "[]:") {
				return endpoint(DefaultHost, DefaultPort), ExposureUncertain
			}
			host, portStr = addr, ""
		}
	}

	port := DefaultPort
	if portStr != "" {
		var err error
		port, err = strconv.Atoi(portStr)
		if err != nil || !validPort(port) {
			return endpoint(DefaultHost, DefaultPort), ExposureUncertain
		}
	}

	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return endpoint(DefaultHost, port), ExposureWildcard
	}
	if host == "localhost" || host == "localhost." {
		return endpoint(DefaultHost, port), ExposureLoopback
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsUnspecified() {
			return endpoint(DefaultHost, port), ExposureWildcard
		}
		if ip.IsLoopback() {
			return endpoint(ip.String(), port), ExposureLoopback
		}
		return endpoint(DefaultHost, port), ExposureRemote
	}
	return endpoint(DefaultHost, port), ExposureUncertain
}

func validPort(port int) bool { return port > 0 && port <= 65535 }

func endpoint(host string, port int) string {
	return net.JoinHostPort(host, strconv.Itoa(port))
}

// IsLoopbackHost 报告主机名是否明确指向环回。
func IsLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
