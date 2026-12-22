package diagnostic

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"mihomo-tray/domain"
	"mihomo-tray/notice"
)

// Format 把白名单报告格式化为可复制的纯文本；每行以 CRLF 结尾。
//
// 构造器不读取环境、配置正文或日志；展示前再次归一化版本、路径和枚举，
// 防止绕过 NewReport 的调用方塞入多行或未知文本。
func Format(report DiagnosticReport) string {
	lines := []string{
		"Mihomo Tray 诊断信息",
		"程序版本：" + diagnosticVersion(report.AppVersion),
		"配置文件：" + diagnosticPath(report.ConfigPath),
		"内核路径：" + diagnosticPath(report.KernelPath),
		"内核 PID：" + diagnosticPID(report.KernelPID),
		"内核管理员：" + diagnosticAdmin(report.KernelAdmin),
		"当前模式：" + diagnosticMode(report.Mode),
		"系统代理：" + onOff(report.SystemProxyOn),
		"TUN：" + onOff(report.TunOn),
		"开机自启：" + onOff(report.AutoStartOn),
		"上次问题：" + diagnosticNotice(report.LastError),
		"配置读取错误：" + diagnosticNotice(report.ConfigError),
	}
	return strings.Join(lines, "\r\n")
}

func diagnosticVersion(version string) string {
	if version == "" {
		return "dev"
	}
	if len(version) > 128 || strings.IndexFunc(version, func(r rune) bool {
		return !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '+' || r == '-')
	}) >= 0 {
		return "未知"
	}
	return version
}

func diagnosticPath(path string) string {
	if clean := LocalPath(path); clean != "" {
		return clean
	}
	return "未知"
}

func diagnosticPID(pid uint32) string {
	if pid == 0 {
		return "未知"
	}
	return strconv.FormatUint(uint64(pid), 10)
}

func diagnosticAdmin(admin domain.TriState) string {
	switch admin {
	case domain.TriYes:
		return "是"
	case domain.TriNo:
		return "否"
	default:
		return "未知"
	}
}

func diagnosticMode(mode notice.Mode) string {
	switch mode {
	case notice.ModeRule:
		return "rule"
	case notice.ModeGlobal:
		return "global"
	case notice.ModeDirect:
		return "direct"
	default:
		return "unknown"
	}
}

func onOff(on bool) string {
	if on {
		return "开"
	}
	return "关"
}

func diagnosticNotice(n notice.Notice) string {
	if !n.Valid() {
		return "无"
	}
	text := n.Text()
	if text == "" || !utf8.ValidString(text) {
		return "无"
	}
	return strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, text)
}
