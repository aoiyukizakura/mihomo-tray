// Package diagnostic 定义可复制的诊断数据模型，不访问剪贴板、文件系统或网络。
package diagnostic

import (
	"path/filepath"
	"strings"

	"mihomo-tray/domain"
	"mihomo-tray/notice"
)

// DiagnosticReport 只由白名单参数组成；它不接收 config.Config、HTTP 客户端或 error。
// 所有字段都是可安全展示/复制的值，原始响应体、配置正文、命令行和 secret 不在其中。
type DiagnosticReport struct {
	AppVersion    string
	ConfigPath    string
	KernelPath    string
	KernelPID     uint32
	KernelAdmin   domain.TriState
	Mode          notice.Mode
	SystemProxyOn bool
	TunOn         bool
	AutoStartOn   bool
	LastError     notice.Notice
	ConfigError   notice.Notice
}

// NewReport 从已经归一化的观测值构造报告；未知值保持零值，由展示层写成“未知”。
func NewReport(appVersion string) DiagnosticReport {
	if appVersion == "" {
		appVersion = "dev"
	}
	return DiagnosticReport{AppVersion: appVersion, KernelAdmin: domain.TriUnknown}
}

// LocalPath 将定位路径归一化为绝对路径；空串、相对路径和不可解析路径视为未知。
//
// 只输出绝对路径本身，不读取环境变量、命令行或配置正文。
func LocalPath(path string) string {
	if path == "" || !filepath.IsAbs(path) {
		return ""
	}
	if strings.IndexFunc(path, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
		return ""
	}
	return filepath.Clean(path)
}
