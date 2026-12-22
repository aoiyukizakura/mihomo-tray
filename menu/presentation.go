package menu

import (
	"strings"

	"mihomo-tray/domain"
	"mihomo-tray/notice"
	"mihomo-tray/state"
)

// lineKind 是菜单信息层级，顺序即优先级：风险、配置安全提示、D1 常驻、进行态、短成功、状态。
type lineKind uint8

const (
	lineRisk lineKind = iota
	lineConfigWarning
	lineIssue
	lineOperation
	lineSuccess
	lineStatus
)

// renderedLine 只含某个瞬间可见的行；能否出现由不可变 ViewModel 推导，不读写菜单 API。
type renderedLine struct {
	id       string
	kind     lineKind
	text     string
	tooltip  string
	issueKey state.IssueKey
}

var riskOrder = []state.RiskCode{
	state.RiskExitIncomplete,
	state.RiskProxyExternalKernel,
	state.RiskProxyKernelDown,
	state.RiskProxyAuthFailed,
	state.RiskProxyKernelUnresponsive,
	state.RiskProxyKernelUnknown,
}

var warningOrder = []state.WarningCode{
	state.WarningControllerExposedNoSecret,
	state.WarningControllerExposed,
	state.WarningControllerUncertain,
}

var issueOrder = []state.IssueKey{
	state.IssueConfig,
	state.IssueReload,
	state.IssueMode,
	state.IssueProxyEnable,
	state.IssueProxyDisable,
	state.IssueTunEnable,
	state.IssueTunDisable,
	state.IssueKernelStart,
	state.IssueKernelRestart,
	state.IssueKernelStop,
	state.IssueAutoStartEnable,
	state.IssueAutoStartDisable,
	state.IssueDiagnostics,
	state.IssueOpenConfig,
	state.IssueGeneral,
}

func riskLineID(code state.RiskCode) string       { return "risk:" + string(code) }
func warningLineID(code state.WarningCode) string { return "warning:" + string(code) }
func issueLineID(key state.IssueKey) string       { return "issue:" + string(key) }

// renderLines 生成同屏信息，不丢失任何一类，并保持风险优先、常驻问题稳定顺序。
func renderLines(s state.ViewModel) []renderedLine {
	lines := make([]renderedLine, 0, len(s.Risks)+len(s.ConfigWarnings)+len(s.Issues)+4)

	risks := make(map[state.RiskCode]bool, len(s.Risks))
	for _, risk := range s.Risks {
		risks[risk.Code] = true
	}
	orderedRisks := append([]state.RiskCode{}, riskOrder...)
	for _, risk := range s.Risks {
		if !containsRiskCode(orderedRisks, risk.Code) {
			orderedRisks = append(orderedRisks, risk.Code)
		}
	}
	seenRisks := make(map[state.RiskCode]bool, len(risks))
	for _, code := range orderedRisks {
		if !risks[code] || seenRisks[code] {
			continue
		}
		seenRisks[code] = true
		lines = append(lines, renderedLine{
			id:      riskLineID(code),
			kind:    lineRisk,
			text:    "⚠️ " + riskLabel(code),
			tooltip: riskLabel(code) + "；风险随真实状态恢复自动消失，不能用清除问题代替修复。",
		})
	}

	warnings := make(map[state.WarningCode]bool, len(s.ConfigWarnings))
	for _, warning := range s.ConfigWarnings {
		warnings[warning.Code] = true
	}
	orderedWarnings := append([]state.WarningCode{}, warningOrder...)
	for _, warning := range s.ConfigWarnings {
		if !containsWarningCode(orderedWarnings, warning.Code) {
			orderedWarnings = append(orderedWarnings, warning.Code)
		}
	}
	seenWarnings := make(map[state.WarningCode]bool, len(warnings))
	for _, code := range orderedWarnings {
		if !warnings[code] || seenWarnings[code] {
			continue
		}
		seenWarnings[code] = true
		lines = append(lines, renderedLine{
			id:      warningLineID(code),
			kind:    lineConfigWarning,
			text:    "⚠️ " + warningLabel(code),
			tooltip: warningLabel(code) + "；这是配置安全提示，不是可清除的操作错误。",
		})
	}

	issues := make(map[state.IssueKey]notice.Notice, len(s.Issues))
	for _, issue := range s.Issues {
		if _, exists := issues[issue.Key]; !exists {
			issues[issue.Key] = issue.Notice
		}
	}
	orderedIssues := append([]state.IssueKey{}, issueOrder...)
	for _, issue := range s.Issues {
		if !containsIssueKey(orderedIssues, issue.Key) {
			orderedIssues = append(orderedIssues, issue.Key)
		}
	}
	for _, key := range orderedIssues {
		n, ok := issues[key]
		if !ok || !n.Valid() {
			continue
		}
		title := "❌ " + n.Text() + "（点击清除）"
		lines = append(lines, renderedLine{
			id:       issueLineID(key),
			kind:     lineIssue,
			text:     title,
			tooltip:  n.Text() + "。点击仅清除这一条；风险条件仍成立时告警会继续显示。",
			issueKey: key,
		})
	}

	if label := operationLabel(s.Operation); label != "" {
		hideDuplicate := s.Operation == domain.OpExitIncomplete && containsRiskCode(orderedRisks, state.RiskExitIncomplete)
		if !hideDuplicate {
			lines = append(lines, renderedLine{
				id:      "operation",
				kind:    lineOperation,
				text:    label,
				tooltip: label,
			})
		}
	}

	if s.Success.Valid() {
		text := "✅ " + s.Success.Text()
		lines = append(lines, renderedLine{
			id:      "success",
			kind:    lineSuccess,
			text:    text,
			tooltip: text,
		})
	}

	status := statusLabel(s)
	lines = append(lines, renderedLine{
		id:      "status",
		kind:    lineStatus,
		text:    status,
		tooltip: status,
	})

	return lines
}

func containsRiskCode(codes []state.RiskCode, code state.RiskCode) bool {
	for _, candidate := range codes {
		if candidate == code {
			return true
		}
	}
	return false
}

func containsWarningCode(codes []state.WarningCode, code state.WarningCode) bool {
	for _, candidate := range codes {
		if candidate == code {
			return true
		}
	}
	return false
}

func containsIssueKey(keys []state.IssueKey, key state.IssueKey) bool {
	for _, candidate := range keys {
		if candidate == key {
			return true
		}
	}
	return false
}

// statusLabel 是 F1 的状态事实摘要：只根据观测与显式操作态表述，不把未知伪装成停止。
func statusLabel(s state.ViewModel) string {
	switch s.Operation {
	case domain.OpStartingKernel, domain.OpWaitingElevation, domain.OpHelperRunning, domain.OpVerifyingKernel:
		return "内核启动中 · 模式未知"
	case domain.OpRestartingKernel:
		return "内核重启中 · 模式未知"
	case domain.OpStoppingKernel:
		return "内核停止中 · 模式未知"
	}
	return kernelStatus(s.Facts)
}

func kernelStatus(facts state.Facts) string {
	kernel := facts.Kernel
	if kernel.API.Health == domain.APIUsable {
		return "内核运行中 · " + modeLabel(facts.Mode)
	}
	if kernel.API.Health == domain.APIAuthFailed {
		return "内核 API 鉴权失败 · 模式未知"
	}
	if kernel.Process.State == domain.ProcessAbsent {
		return "内核未运行 · 模式未知"
	}
	if kernel.API.Health == domain.APIUnresponsive {
		return "内核无响应 · 模式未知"
	}
	if kernel.Process.State == domain.ProcessPresentUnowned {
		return "检测到外部内核 · 模式未知"
	}
	return "内核状态未知 · 模式未知"
}

func modeLabel(mode notice.Mode) string {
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

type actionID string

const (
	actionProxy       actionID = "proxy"
	actionRule        actionID = "rule"
	actionGlobal      actionID = "global"
	actionDirect      actionID = "direct"
	actionTun         actionID = "tun"
	actionReload      actionID = "reload"
	actionRestart     actionID = "restart"
	actionAutoStart   actionID = "autostart"
	actionDiagnostics actionID = "diagnostics"
	actionQuit        actionID = "quit"
)

type actionView struct {
	id        actionID
	text      string
	tooltip   string
	enabled   bool
	checked   bool
	checkable bool
}

// renderActions 统一生成 F5 可用性与禁用原因；原因直接写进标题，因为 Windows 不显示单项 tooltip。
func renderActions(s state.ViewModel) []actionView {
	exitReason := exitUnavailableReason(s.Operation)
	kernelReason := kernelActionUnavailableReason(s)

	proxy := actionView{id: actionProxy, text: "系统代理", tooltip: "开启/关闭系统代理", enabled: exitReason == "", checked: s.Facts.SystemProxy, checkable: true}
	applyUnavailableReason(&proxy, exitReason)

	rule := actionView{id: actionRule, text: "规则模式", tooltip: "按规则分流", enabled: kernelReason == "", checked: s.Facts.Mode == notice.ModeRule, checkable: true}
	applyUnavailableReason(&rule, kernelReason)
	global := actionView{id: actionGlobal, text: "全局模式", tooltip: "全部走代理", enabled: kernelReason == "", checked: s.Facts.Mode == notice.ModeGlobal, checkable: true}
	applyUnavailableReason(&global, kernelReason)
	direct := actionView{id: actionDirect, text: "直连模式", tooltip: "全部直连", enabled: kernelReason == "", checked: s.Facts.Mode == notice.ModeDirect, checkable: true}
	applyUnavailableReason(&direct, kernelReason)

	tun := actionView{id: actionTun, text: "TUN 模式", tooltip: "开启/关闭虚拟网卡", enabled: kernelReason == "", checked: s.Facts.TunKnown && s.Facts.TunOn, checkable: true}
	applyUnavailableReason(&tun, kernelReason)
	reload := actionView{id: actionReload, text: "重载配置", tooltip: "让 mihomo 重新加载配置文件", enabled: kernelReason == ""}
	applyUnavailableReason(&reload, kernelReason)
	restart := actionView{id: actionRestart, text: "重启内核", tooltip: "程序会停止受管内核并重新启动；不会接管外部或未知进程", enabled: restartAvailable(s)}
	autoStart := actionView{id: actionAutoStart, text: "开机自启动", tooltip: "登录 Windows 时自动运行", enabled: exitReason == "", checked: s.Facts.AutoStart, checkable: true}
	applyUnavailableReason(&autoStart, exitReason)
	diagnostics := actionView{id: actionDiagnostics, text: "复制诊断信息", tooltip: "复制版本、路径、状态与受控问题摘要；不含配置正文或密钥", enabled: exitReason == ""}
	applyUnavailableReason(&diagnostics, exitReason)
	quit := actionView{id: actionQuit, text: "退出", tooltip: "关闭系统代理并退出", enabled: exitReason == ""}
	applyUnavailableReason(&quit, exitReason)

	return []actionView{proxy, rule, global, direct, tun, reload, restart, autoStart, diagnostics, quit}
}

// restartAvailable 仅在 D5 明确给出了“重启内核”修复路径时显示动作。
func restartAvailable(s state.ViewModel) bool {
	if !s.Facts.SystemProxy || exitUnavailableReason(s.Operation) != "" || s.Operation.BlocksKernel() {
		return false
	}
	kernel := s.Facts.Kernel
	if kernel.API.Health == domain.APIAuthFailed {
		return false
	}
	switch kernel.Process.State {
	case domain.ProcessAbsent:
		return true
	case domain.ProcessPresentManaged:
		return kernel.API.Health == domain.APIUnresponsive
	default:
		return false
	}
}

func applyUnavailableReason(action *actionView, reason string) {
	if reason == "" {
		return
	}
	action.enabled = false
	action.text += "（" + reason + "）"
	action.tooltip += "（当前不可用：" + reason + "）"
}

func exitUnavailableReason(op domain.OperationState) string {
	switch op {
	case domain.OpExiting:
		return "正在退出"
	case domain.OpExitIncomplete:
		return "退出清理未完成"
	default:
		return ""
	}
}

func kernelActionUnavailableReason(s state.ViewModel) string {
	if reason := exitUnavailableReason(s.Operation); reason != "" {
		return reason
	}
	if s.Operation == domain.OpReloading {
		return "重载进行中"
	}
	if s.Operation.BlocksKernel() {
		if label := strings.TrimSuffix(operationLabel(s.Operation), "…"); label != "" {
			return label
		}
		return "内核操作进行中"
	}

	kernel := s.Facts.Kernel
	if kernel.Process.State == domain.ProcessPresentUnowned {
		return "内核不受本应用管理"
	}
	if kernel.API.Health == domain.APIAuthFailed {
		return "API 鉴权失败"
	}
	if kernel.Process.State == domain.ProcessAbsent {
		return "内核未运行"
	}
	if kernel.Process.State != domain.ProcessPresentManaged {
		return "内核状态未知"
	}
	switch kernel.API.Health {
	case domain.APIUsable:
		return ""
	case domain.APIUnresponsive:
		return "内核无响应"
	case domain.APIUnchecked:
		return "内核状态未知"
	default:
		return "内核 API 不可用"
	}
}
