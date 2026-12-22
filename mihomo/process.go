package mihomo

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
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

// IsRunning 检查是否有 mihomo.exe 在运行。
func IsRunning() bool {
	pids, err := PIDs()
	return err == nil && len(pids) > 0
}

// Start 在后台启动 mihomo.exe（隐藏控制台）。
//
// 查找顺序：PATH → 程序自身目录 → scoop shims。
// configPath 非空时以 `-f <configPath>` 启动，让内核与托盘读取同一份配置。
func Start(configPath string) error {
	mihomoPath, err := findMihomo()
	if err != nil {
		return err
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
		return fmt.Errorf("启动 mihomo 失败 (%s): %w", mihomoPath, err)
	}

	// 释放进程句柄，让 mihomo 独立存活。
	go func() {
		_ = cmd.Wait()
	}()
	return nil
}

// Stop 终止所有 mihomo.exe 进程。
func Stop() error {
	pids, err := PIDs()
	if err != nil {
		return fmt.Errorf("枚举 mihomo 进程失败: %w", err)
	}
	if len(pids) == 0 {
		return nil
	}

	var firstErr error
	for _, pid := range pids {
		handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, pid)
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("结束 mihomo (pid %d) 失败: %w", pid, err)
			}
			continue
		}
		err = windows.TerminateProcess(handle, 1)
		windows.CloseHandle(handle)
		if err != nil && firstErr == nil {
			firstErr = fmt.Errorf("结束 mihomo (pid %d) 失败: %w", pid, err)
		}
	}
	return firstErr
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

	return "", fmt.Errorf("未找到 mihomo.exe：请确保 mihomo 已安装并添加到 PATH（scoop 用户请确认 scoop/shims 在 PATH 中）")
}
