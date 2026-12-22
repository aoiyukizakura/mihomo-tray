// Package notice 是界面、问题存储和诊断之间唯一的受控消息语言。
//
// 原始 error、HTTP 响应体和解析文本在系统边界内完成分类，不进入本包。
// Notice 的字段不导出，调用方只能选择目录条目并附带经过归一化的数值或枚举参数。
package notice

import (
	"fmt"
	"strings"
)

// Code 是固定消息目录的标识。
type Code string

// 成功反馈。
const (
	ProxyEnabled      Code = "proxy_enabled"
	ProxyDisabled     Code = "proxy_disabled"
	ModeChanged       Code = "mode_changed"
	TunEnabled        Code = "tun_enabled"
	TunDisabled       Code = "tun_disabled"
	Reloaded          Code = "reloaded"
	AutoStartEnabled  Code = "autostart_enabled"
	AutoStartDisabled Code = "autostart_disabled"
	DiagnosticsCopied Code = "diagnostics_copied"
	KernelRestarted   Code = "kernel_restarted"
)

// 失败与警告反馈。
const (
	APIAuthFailed            Code = "api_auth_failed"
	APITimeout               Code = "api_timeout"
	APIUnreachable           Code = "api_unreachable"
	APIBadResponse           Code = "api_bad_response"
	APIServerError           Code = "api_server_error"
	APIUnexpectedStatus      Code = "api_unexpected_status"
	KernelNotFound           Code = "kernel_not_found"
	KernelStartFailed        Code = "kernel_start_failed"
	KernelStartTimeout       Code = "kernel_start_timeout"
	KernelNotReadyAuthFailed Code = "kernel_not_ready_auth_failed"
	KernelNotRunning         Code = "kernel_not_running"
	KernelRestartFailed      Code = "kernel_restart_failed"
	KernelStopFailed         Code = "kernel_stop_failed"
	ProxyEnableFailed        Code = "proxy_enable_failed"
	ProxyDisableFailed       Code = "proxy_disable_failed"
	ModeChangeFailed         Code = "mode_change_failed"
	TunEnableFailed          Code = "tun_enable_failed"
	TunDisableFailed         Code = "tun_disable_failed"
	ReloadFailed             Code = "reload_failed"
	ReloadResultUnknown      Code = "reload_result_unknown"
	AutoStartEnableFailed    Code = "autostart_enable_failed"
	AutoStartDisableFailed   Code = "autostart_disable_failed"
	ConfigMissing            Code = "config_missing"
	ConfigUnreadable         Code = "config_unreadable"
	ConfigInvalidYAML        Code = "config_invalid_yaml"
	ConfigFieldInvalid       Code = "config_field_invalid"
	ClipboardUnavailable     Code = "clipboard_unavailable"
	OpenConfigUnsupported    Code = "open_config_unsupported"
	OpenConfigFailed         Code = "open_config_failed"
	ElevationCancelled       Code = "elevation_cancelled"
	ElevationDenied          Code = "elevation_denied"
	ElevationUnavailable     Code = "elevation_unavailable"
	HelperFailed             Code = "helper_failed"
	HelperTimeout            Code = "helper_timeout"
	TargetNotManaged         Code = "target_not_managed"
	TargetMismatch           Code = "target_mismatch"
	InternalFailure          Code = "internal_failure"
)

// Severity 决定呈现语义，不依赖颜色。
type Severity string

const (
	SeveritySuccess Severity = "success"
	SeverityWarning Severity = "warning"
	SeverityError   Severity = "error"
)

// Mode 是内核模式的受控枚举；无法识别的值统一为 unknown。
type Mode string

const (
	ModeRule    Mode = "rule"
	ModeGlobal  Mode = "global"
	ModeDirect  Mode = "direct"
	ModeUnknown Mode = "unknown"
)

// ParseMode 只接受四个已知枚举，其余内容（包括控制字符）不保留。
func ParseMode(value string) Mode {
	switch Mode(strings.TrimSpace(value)) {
	case ModeRule:
		return ModeRule
	case ModeGlobal:
		return ModeGlobal
	case ModeDirect:
		return ModeDirect
	default:
		return ModeUnknown
	}
}

type catalogEntry struct {
	severity Severity
}

var catalog = map[Code]catalogEntry{
	ProxyEnabled:             {SeveritySuccess},
	ProxyDisabled:            {SeveritySuccess},
	ModeChanged:              {SeveritySuccess},
	TunEnabled:               {SeveritySuccess},
	TunDisabled:              {SeveritySuccess},
	Reloaded:                 {SeveritySuccess},
	AutoStartEnabled:         {SeveritySuccess},
	AutoStartDisabled:        {SeveritySuccess},
	DiagnosticsCopied:        {SeveritySuccess},
	KernelRestarted:          {SeveritySuccess},
	APIAuthFailed:            {SeverityError},
	APITimeout:               {SeverityError},
	APIUnreachable:           {SeverityError},
	APIBadResponse:           {SeverityError},
	APIServerError:           {SeverityError},
	APIUnexpectedStatus:      {SeverityError},
	KernelNotFound:           {SeverityError},
	KernelStartFailed:        {SeverityError},
	KernelStartTimeout:       {SeverityError},
	KernelNotReadyAuthFailed: {SeverityError},
	KernelNotRunning:         {SeverityError},
	KernelRestartFailed:      {SeverityError},
	KernelStopFailed:         {SeverityError},
	ProxyEnableFailed:        {SeverityError},
	ProxyDisableFailed:       {SeverityError},
	ModeChangeFailed:         {SeverityError},
	TunEnableFailed:          {SeverityError},
	TunDisableFailed:         {SeverityError},
	ReloadFailed:             {SeverityError},
	ReloadResultUnknown:      {SeverityWarning},
	AutoStartEnableFailed:    {SeverityError},
	AutoStartDisableFailed:   {SeverityError},
	ConfigMissing:            {SeverityError},
	ConfigUnreadable:         {SeverityError},
	ConfigInvalidYAML:        {SeverityError},
	ConfigFieldInvalid:       {SeverityError},
	ClipboardUnavailable:     {SeverityError},
	OpenConfigUnsupported:    {SeverityWarning},
	OpenConfigFailed:         {SeverityError},
	ElevationCancelled:       {SeverityWarning},
	ElevationDenied:          {SeverityError},
	ElevationUnavailable:     {SeverityWarning},
	HelperFailed:             {SeverityError},
	HelperTimeout:            {SeverityError},
	TargetNotManaged:         {SeverityError},
	TargetMismatch:           {SeverityError},
	InternalFailure:          {SeverityError},
}

// AllCodes 返回目录的副本，供静态完整性和渲染测试遍历。
func AllCodes() []Code {
	codes := make([]Code, 0, len(catalog))
	for code := range catalog {
		codes = append(codes, code)
	}
	return codes
}

// Notice 是目录条目与少量安全参数的组合。零值表示“没有消息”。
type Notice struct {
	code   Code
	port   int
	status int
	line   int
	column int
	mode   Mode
}

// New 按目录构造消息；未知 Code 回退到 InternalFailure，不回显调用方的值。
func New(code Code) Notice {
	if code == "" {
		return Notice{}
	}
	return Notice{code: knownCode(code)}
}

// WithPort 构造含端口的成功提示；越界端口不会进入状态。
func WithPort(code Code, port int) Notice {
	n := New(code)
	if n.code == "" {
		return n
	}
	if port > 0 && port <= 65535 {
		n.port = port
	}
	return n
}

// WithStatus 构造含 HTTP 状态码的 API 消息；只接受三位状态码。
func WithStatus(code Code, status int) Notice {
	n := New(code)
	if n.code == "" {
		return n
	}
	if status >= 100 && status <= 999 {
		n.status = status
	}
	return n
}

// WithMode 构造含白名单模式枚举的消息。
func WithMode(code Code, mode Mode) Notice {
	n := New(code)
	if n.code == "" {
		return n
	}
	n.mode = ParseMode(string(mode))
	return n
}

// WithPosition 构造含配置行、列（可选）的消息；越界位置被丢弃。
func WithPosition(code Code, line, column int) Notice {
	n := New(code)
	if n.code == "" {
		return n
	}
	if line > 0 && line <= 1000000 {
		n.line = line
		if column > 0 && column <= 1000000 {
			n.column = column
		}
	}
	return n
}

func knownCode(code Code) Code {
	if _, ok := catalog[code]; ok {
		return code
	}
	return InternalFailure
}

// Valid 报告是否存在受控目录条目。
func (n Notice) Valid() bool { return n.code != "" }

// Code 返回受控目录标识。
func (n Notice) Code() Code { return n.code }

// Severity 返回目录定义的严重级别。
func (n Notice) Severity() Severity {
	if n.code == "" {
		return ""
	}
	return catalog[knownCode(n.code)].severity
}

// Mode 返回归一化后的枚举参数（仅 ModeChanged 使用）。
func (n Notice) Mode() Mode {
	if n.code != ModeChanged {
		return ModeUnknown
	}
	return ParseMode(string(n.mode))
}

// Text 从固定目录生成可呈现文案，不使用任何调用方传入的自由文本。
func (n Notice) Text() string {
	switch n.code {
	case "":
		return ""
	case ProxyEnabled:
		if n.port > 0 {
			return fmt.Sprintf("系统代理已开启（端口 %d）", n.port)
		}
		return "系统代理已开启"
	case ProxyDisabled:
		return "系统代理已关闭"
	case ModeChanged:
		mode := n.Mode()
		if mode == ModeUnknown {
			return "代理模式已切换"
		}
		return fmt.Sprintf("模式已切换为 %s", mode)
	case TunEnabled:
		return "TUN 已开启"
	case TunDisabled:
		return "TUN 已关闭"
	case Reloaded:
		return "配置已重载"
	case AutoStartEnabled:
		return "已开启开机自启动"
	case AutoStartDisabled:
		return "已关闭开机自启动"
	case DiagnosticsCopied:
		return "已复制诊断信息"
	case KernelRestarted:
		return "内核已重启"
	case APIAuthFailed:
		return "API 鉴权失败，请核对配置中的 secret、external-controller 或访问权限。"
	case APITimeout:
		return "API 请求超时，内核可能未响应。"
	case APIUnreachable:
		return "无法连接内核 API，请检查内核是否正在运行。"
	case APIBadResponse:
		return "内核 API 返回了无法识别的数据，请稍后重试。"
	case APIServerError:
		if n.status > 0 {
			return fmt.Sprintf("内核 API 返回服务器错误（状态码 %d），请稍后重试。", n.status)
		}
		return "内核 API 返回服务器错误，请稍后重试。"
	case APIUnexpectedStatus:
		if n.status > 0 {
			return fmt.Sprintf("内核 API 请求未成功（状态码 %d），请检查内核状态后重试。", n.status)
		}
		return "内核 API 请求未成功，请检查内核状态后重试。"
	case KernelNotFound:
		return "找不到 mihomo.exe，请确认已安装并加入 PATH。"
	case KernelStartFailed:
		return "无法启动 mihomo 内核，请检查内核路径和配置后重试。"
	case KernelStartTimeout:
		return "内核启动超时，请检查配置或手动运行 mihomo 查看原因。"
	case KernelNotReadyAuthFailed:
		return "内核未就绪：API 鉴权失败，请核对 secret、控制器地址或访问权限。"
	case KernelNotRunning:
		return "内核未运行，请先启动内核。"
	case KernelRestartFailed:
		return "内核重启失败，请检查配置或内核状态后重试。"
	case KernelStopFailed:
		return "无法停止内核，请稍后重试。"
	case ProxyEnableFailed:
		return "开启系统代理失败，请检查系统代理设置后重试。"
	case ProxyDisableFailed:
		return "关闭系统代理失败，请检查系统代理设置后重试。"
	case ModeChangeFailed:
		return "切换代理模式失败，请检查内核状态后重试。"
	case TunEnableFailed:
		return "开启 TUN 失败，请检查内核状态后重试。"
	case TunDisableFailed:
		return "关闭 TUN 失败，请检查内核状态后重试。"
	case ReloadFailed:
		return "重载配置失败，请检查配置后重试。"
	case ReloadResultUnknown:
		return "重载结果未知：请求超时，内核可能已应用配置，请检查当前状态。"
	case AutoStartEnableFailed:
		return "开启开机自启动失败，请检查当前用户权限后重试。"
	case AutoStartDisableFailed:
		return "关闭开机自启动失败，请检查当前用户权限后重试。"
	case ConfigMissing:
		return "配置文件不存在，请检查路径后重试。"
	case ConfigUnreadable:
		return "无法读取配置文件，请检查路径和访问权限。"
	case ConfigInvalidYAML:
		switch {
		case n.line > 0 && n.column > 0:
			return fmt.Sprintf("配置文件 YAML 格式有误（第 %d 行，第 %d 列），请检查后重试。", n.line, n.column)
		case n.line > 0:
			return fmt.Sprintf("配置文件 YAML 格式有误（第 %d 行），请检查后重试。", n.line)
		default:
			return "配置文件 YAML 格式有误，请检查后重试。"
		}
	case ConfigFieldInvalid:
		if n.line > 0 {
			return fmt.Sprintf("配置文件存在无效字段（第 %d 行），请检查后重试。", n.line)
		}
		return "配置文件存在无效字段，请检查后重试。"
	case ClipboardUnavailable:
		return "无法访问剪贴板，可能被其他程序占用，请关闭占用后重试。"
	case OpenConfigUnsupported:
		return "当前模式不支持打开配置文件，请以普通权限启动托盘。"
	case OpenConfigFailed:
		return "无法打开配置文件，请检查文件类型和默认程序后重试。"
	case ElevationCancelled:
		return "未获得管理员授权，操作已取消。"
	case ElevationDenied:
		return "管理员授权被拒绝，操作未执行。"
	case ElevationUnavailable:
		return "当前环境无法请求管理员权限，请检查账户权限。"
	case HelperFailed:
		return "管理员操作失败，请稍后重试。"
	case HelperTimeout:
		return "等待管理员操作超时，结果未知，请检查当前状态。"
	case TargetNotManaged:
		return "目标内核不受当前托盘管理，未执行操作。"
	case TargetMismatch:
		return "目标内核身份不匹配，未执行操作。"
	case InternalFailure:
		return "操作未完成，请稍后重试。"
	default:
		return "操作未完成，请稍后重试。"
	}
}
