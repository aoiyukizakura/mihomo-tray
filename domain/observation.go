// Package domain 定义控制器、状态存储和系统边界共享的纯数据语言。
package domain

import (
	"time"

	"mihomo-tray/notice"
)

// TriState 表达未知不等于否定的三值事实。
type TriState string

const (
	TriUnknown TriState = "unknown"
	TriYes     TriState = "yes"
	TriNo      TriState = "no"
)

// ProcessState 是本机内核进程观测，不包含 API 是否可用。
type ProcessState string

const (
	ProcessAbsent         ProcessState = "absent"
	ProcessPresentManaged ProcessState = "present_managed"
	ProcessPresentUnowned ProcessState = "present_unowned"
	ProcessUnknown        ProcessState = "unknown"
)

// ProcessIdentity 是未来 E 系受管记录使用的身份形状；D 阶段可没有记录。
type ProcessIdentity struct {
	PID       uint32
	CreatedAt uint64
	Path      string
	Admin     TriState
}

// ProcessObservation 是单次进程枚举结果。
type ProcessObservation struct {
	State    ProcessState
	PID      int
	Admin    TriState
	Identity *ProcessIdentity
}

// APIHealth 是一次有界 GET /configs 的受控结果。
type APIHealth string

const (
	APIUsable       APIHealth = "usable"
	APIAuthFailed   APIHealth = "auth_failed"
	APIUnresponsive APIHealth = "unresponsive"
	APIUnchecked    APIHealth = "unchecked"
)

// APIObservation 保存健康结论与仅在 Usable 时有意义的模式/TUN。
type APIObservation struct {
	Health     APIHealth
	Mode       notice.Mode
	Tun        bool
	Problem    notice.Notice
	ObservedAt time.Time
}

// UncheckedAPI 是尚未探测的初始值，不伪装成故障。
func UncheckedAPI() APIObservation {
	return APIObservation{Health: APIUnchecked, Mode: notice.ModeUnknown}
}

// KernelObservation 同时保存两条独立观测轴和已知受管身份。
type KernelObservation struct {
	Process ProcessObservation
	API     APIObservation
	Managed *ProcessIdentity
}

// InitialKernelObservation 是探测完成前的值。
func InitialKernelObservation() KernelObservation {
	return KernelObservation{
		Process: ProcessObservation{State: ProcessUnknown, Admin: TriUnknown},
		API:     UncheckedAPI(),
	}
}

// ProbeResult 是一次轮询交给状态存储的全部事实。
type ProbeResult struct {
	Kernel       KernelObservation
	SystemProxy  bool
	AutoStart    bool
	TrayElevated bool
}

// OperationState 是显式命令的生命周期，不是进程事实。
type OperationState string

const (
	OpIdle             OperationState = "idle"
	OpStartingKernel   OperationState = "starting_kernel"
	OpRestartingKernel OperationState = "restarting_kernel"
	OpReloading        OperationState = "reloading"
	OpStoppingKernel   OperationState = "stopping_kernel"
	OpChangingMode     OperationState = "changing_mode"
	OpChangingTun      OperationState = "changing_tun"
	OpWaitingElevation OperationState = "waiting_elevation"
	OpHelperRunning    OperationState = "helper_running"
	OpVerifyingKernel  OperationState = "verifying_kernel"
	OpExiting          OperationState = "exiting"
	OpExitIncomplete   OperationState = "exit_incomplete"
)

// Active 报告是否有命令在进行态。
func (o OperationState) Active() bool { return o != "" && o != OpIdle }

// BlocksKernel 报告是否占用同一内核的写操作槽。
func (o OperationState) BlocksKernel() bool {
	switch o {
	case OpStartingKernel, OpRestartingKernel, OpReloading, OpStoppingKernel,
		OpChangingMode, OpChangingTun, OpWaitingElevation, OpHelperRunning,
		OpVerifyingKernel, OpExiting, OpExitIncomplete:
		return true
	default:
		return false
	}
}
