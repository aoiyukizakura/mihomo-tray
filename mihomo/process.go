package mihomo

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"mihomo-tray/domain"
	"mihomo-tray/notice"
)

const exeName = "mihomo.exe"

// PIDs 返回所有 mihomo.exe 进程号。
//
// 使用进程快照而不是 tasklist 子进程：不依赖系统语言，也不产生额外进程。
func PIDs() ([]uint32, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snapshot)

	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	var pids []uint32
	for err := windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), exeName) {
			pids = append(pids, entry.ProcessID)
		}
	}
	return pids, nil
}

// IsRunning 检查是否有 mihomo.exe 在运行（仅兼容辅助，不用于健康判断）。
func IsRunning() bool {
	pids, err := PIDs()
	return err == nil && len(pids) > 0
}

// Start 在后台启动 mihomo.exe（隐藏控制台），并记录本次进程身份。
//
// 查找顺序：PATH → 程序自身目录 → scoop shims。
// configPath 非空时以 `-f <configPath>` 启动，让内核与托盘读取同一份配置。
func Start(configPath string) (domain.ProcessIdentity, notice.Notice) {
	mihomoPath, err := findMihomo()
	if err != nil {
		return domain.ProcessIdentity{}, notice.New(notice.KernelNotFound)
	}

	args := []string{}
	if configPath != "" {
		args = append(args, "-f", configPath)
	}

	cmd := exec.Command(mihomoPath, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP,
	}
	if err := cmd.Start(); err != nil {
		return domain.ProcessIdentity{}, notice.New(notice.KernelStartFailed)
	}

	pid := uint32(cmd.Process.Pid)
	identity, err := queryProcessIdentity(pid)
	if err != nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
		return domain.ProcessIdentity{}, notice.New(notice.KernelStartFailed)
	}
	// 释放进程句柄，让 mihomo 独立存活。
	go func() { _ = cmd.Wait() }()
	return identity, notice.Notice{}
}

// ObserveProcess 把本机进程枚举与托盘受管记录分开，供健康观测使用。
func ObserveProcess(managed *domain.ProcessIdentity) domain.ProcessObservation {
	pids, err := PIDs()
	if err != nil {
		return domain.ProcessObservation{State: domain.ProcessUnknown, Admin: domain.TriUnknown}
	}
	if len(pids) == 0 {
		return domain.ProcessObservation{State: domain.ProcessAbsent, Admin: domain.TriUnknown}
	}

	var unowned *domain.ProcessObservation
	for _, pid := range pids {
		identity, err := queryProcessIdentity(pid)
		if err != nil {
			return domain.ProcessObservation{State: domain.ProcessUnknown, Admin: domain.TriUnknown}
		}
		if managed != nil && sameIdentity(*managed, identity) {
			admin := managed.Admin
			if admin == "" {
				admin = domain.TriUnknown
			}
			copyID := identity
			copyID.Admin = admin
			return domain.ProcessObservation{
				State:    domain.ProcessPresentManaged,
				PID:      int(identity.PID),
				Admin:    admin,
				Identity: &copyID,
			}
		}
		if unowned == nil {
			firstIdentity := identity
			firstIdentity.Admin = domain.TriUnknown
			candidate := domain.ProcessObservation{
				State:    domain.ProcessPresentUnowned,
				PID:      int(identity.PID),
				Admin:    domain.TriUnknown,
				Identity: &firstIdentity,
			}
			unowned = &candidate
		}
	}
	if unowned != nil {
		return *unowned
	}
	return domain.ProcessObservation{State: domain.ProcessUnknown, Admin: domain.TriUnknown}
}

func sameIdentity(a, b domain.ProcessIdentity) bool {
	if a.PID == 0 || a.PID != b.PID {
		return false
	}
	if a.CreatedAt != 0 && a.CreatedAt != b.CreatedAt {
		return false
	}
	if a.Path != "" && b.Path != "" && !strings.EqualFold(filepath.Clean(a.Path), filepath.Clean(b.Path)) {
		return false
	}
	return true
}

// StopManaged 只终止身份仍匹配的托盘受管进程，不批量清理同名进程。
func StopManaged(managed *domain.ProcessIdentity) notice.Notice {
	if managed == nil || managed.PID == 0 {
		return notice.Notice{}
	}
	handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, managed.PID)
	if err != nil {
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return notice.Notice{}
		}
		return notice.New(notice.KernelStopFailed)
	}
	defer windows.CloseHandle(handle)

	creation, err := processCreation(handle)
	if err != nil {
		return notice.New(notice.KernelStopFailed)
	}
	path, _ := processPath(handle)
	current := domain.ProcessIdentity{PID: managed.PID, CreatedAt: creation, Path: path}
	if !sameIdentity(*managed, current) {
		return notice.New(notice.TargetMismatch)
	}
	if err := windows.TerminateProcess(handle, 1); err != nil {
		return notice.New(notice.KernelStopFailed)
	}
	event, err := windows.WaitForSingleObject(handle, 5000)
	if err != nil || event != windows.WAIT_OBJECT_0 {
		return notice.New(notice.KernelStopFailed)
	}
	return notice.Notice{}
}

func queryProcessIdentity(pid uint32) (domain.ProcessIdentity, error) {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return domain.ProcessIdentity{}, err
	}
	defer windows.CloseHandle(handle)

	created, err := processCreation(handle)
	if err != nil {
		return domain.ProcessIdentity{}, err
	}
	path, err := processPath(handle)
	if err != nil {
		return domain.ProcessIdentity{}, err
	}
	return domain.ProcessIdentity{PID: pid, CreatedAt: created, Path: path, Admin: domain.TriUnknown}, nil
}

func processCreation(handle windows.Handle) (uint64, error) {
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(handle, &creation, &exit, &kernel, &user); err != nil {
		return 0, err
	}
	return uint64(creation.HighDateTime)<<32 | uint64(creation.LowDateTime), nil
}

func processPath(handle windows.Handle) (string, error) {
	buf := make([]uint16, 32768)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(handle, 0, &buf[0], &size); err != nil {
		return "", err
	}
	return windows.UTF16ToString(buf[:size]), nil
}

// findMihomo 依次在 PATH、自身目录、scoop shims 中查找 mihomo.exe。
func findMihomo() (string, error) {
	if p, err := exec.LookPath(exeName); err == nil {
		return p, nil
	}
	if p, err := exec.LookPath("mihomo"); err == nil {
		return p, nil
	}

	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), exeName)
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}

	if home, err := os.UserHomeDir(); err == nil {
		shim := filepath.Join(home, "scoop", "shims", exeName)
		if _, err := os.Stat(shim); err == nil {
			return shim, nil
		}
	}

	return "", errors.New("mihomo executable not found")
}

// FindExecutable 返回当前解析到的 mihomo 绝对路径；无法确定时返回空串。
//
// 只读文件系统定位，不启动内核；诊断报告只展示路径，不把它当成管理员状态依据。
func FindExecutable() string {
	path, err := findMihomo()
	if err != nil {
		return ""
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	return absolute
}
