package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/getlantern/systray"
	"golang.org/x/sys/windows"

	"mihomo-tray/autostart"
	"mihomo-tray/clipboard"
	"mihomo-tray/config"
	"mihomo-tray/controller"
	"mihomo-tray/domain"
	"mihomo-tray/icons"
	"mihomo-tray/menu"
	"mihomo-tray/mihomo"
	"mihomo-tray/notice"
	"mihomo-tray/state"
	"mihomo-tray/sysproxy"
)

// pollInterval 是状态轮询周期。
const pollInterval = 5 * time.Second

// defaultVersion 用于未注入版本的本地 go run / go build。
const defaultVersion = "dev"

// version 由构建脚本通过 -X main.version=<validated> 注入。
var version = defaultVersion

// mutexName 用于单实例检测。使用 Global 命名空间，跨登录会话也有效。
const mutexName = `Global\mihomo-tray`

func main() {
	configPath := flag.String("config", "",
		"mihomo 配置文件路径（默认 %USERPROFILE%\\.config\\mihomo\\config.yaml，也可用环境变量 MIHOMO_CONFIG 指定）")
	showVersion := flag.Bool("version", false, "打印版本并退出")
	flag.Parse()
	if *showVersion {
		fmt.Fprintln(os.Stdout, version)
		return
	}

	// 已有一个实例在跑时直接退出，避免弹出多余的 UAC 提示。
	if instanceRunning() {
		showInfo("mihomo-tray", "mihomo-tray 已在运行，请使用系统托盘图标。")
		return
	}

	if !isElevated() {
		relaunchElevated(*configPath)
		return
	}

	mutex, ok := acquireInstance()
	if !ok {
		return
	}
	defer windows.CloseHandle(mutex)

	run(*configPath)
}

// run 是提权后的主流程。
func run(configPath string) {
	path, pathErr := config.ResolvePath(configPath)
	var cfg *config.Config
	var cfgErr notice.Notice
	if pathErr.Valid() {
		cfg = config.Default()
		cfgErr = pathErr
	} else {
		cfg, cfgErr = config.Load(path)
	}

	client := mihomo.NewClient(cfg.ControllerAddr, cfg.Secret)
	poll := state.NewPoller(nil, nil)
	poll.SetConfigWarnings(cfg.ControllerWarnings())
	kernel := newKernelAdapter(client, path)

	ctrl := controller.New(controller.Options{
		Kernel:       kernel,
		SystemProxy:  systemProxyAdapter{},
		AutoStart:    autoStartAdapter{},
		Clipboard:    clipboardAdapter{},
		Poll:         poll,
		Bypass:       cfg.FakeIPFilter,
		MixedPort:    cfg.MixedPort,
		ExePath:      executablePath(),
		TrayElevated: isElevated(),
		AppVersion:   version,
		ConfigPath:   path,
		KernelPath:   mihomo.FindExecutable(),
	})

	// 退出路径有两条（菜单 Quit 与 systray.Quit 回调），用 Once 保证只清理一次。
	var shutdownOnce sync.Once
	shutdown := func() {
		shutdownOnce.Do(ctrl.Shutdown)
	}

	m := menu.New(&actions{ctrl: ctrl, shutdown: shutdown}, version)

	systray.Run(func() {
		systray.SetIcon(icons.Gray)
		m.Build()
		poll.SetHandler(func(s state.ViewModel) {
			m.Apply(s)
			systray.SetIcon(iconFor(s))
		})

		if cfgErr.Valid() {
			ctrl.ReportConfigFailure(cfgErr)
		}

		if cfgErr.Valid() {
			// 配置未成功加载时不自动拉起内核；保留配置问题待用户处理。
			poll.Trigger()
		} else {
			ctrl.InitialState()
		}
		go poll.Start(pollInterval)
	}, func() {
		shutdown()
	})
}

// actions 把菜单点击接到 controller，并负责退出。
type actions struct {
	ctrl     *controller.Controller
	shutdown func()
	quitOnce sync.Once
}

func (a *actions) ToggleProxy()        { a.ctrl.ToggleProxy() }
func (a *actions) SetMode(mode string) { a.ctrl.SetMode(mode) }
func (a *actions) ToggleTUN()          { a.ctrl.ToggleTUN() }
func (a *actions) Reload()             { a.ctrl.Reload() }
func (a *actions) RestartKernel()      { a.ctrl.RestartKernel() }
func (a *actions) ToggleAutoStart()    { a.ctrl.ToggleAutoStart() }
func (a *actions) CopyDiagnostics()    { a.ctrl.CopyDiagnostics() }
func (a *actions) ClearIssue(key state.IssueKey) {
	a.ctrl.ClearIssue(key)
}

func (a *actions) Quit() {
	a.quitOnce.Do(func() {
		a.shutdown()
		systray.Quit()
	})
}

// kernelAdapter 把 mihomo 包适配成 controller.Kernel，并记住本托盘启动的受管身份。
type kernelAdapter struct {
	client     *mihomo.Client
	configPath string

	mu      sync.Mutex
	managed *domain.ProcessIdentity
}

func newKernelAdapter(client *mihomo.Client, configPath string) *kernelAdapter {
	return &kernelAdapter{client: client, configPath: configPath}
}

func (k *kernelAdapter) Start() notice.Notice {
	identity, failure := mihomo.Start(k.configPath)
	if failure.Valid() {
		return failure
	}
	k.mu.Lock()
	k.managed = &identity
	k.mu.Unlock()
	return notice.Notice{}
}

func (k *kernelAdapter) Stop() notice.Notice {
	k.mu.Lock()
	managed := k.managed
	k.managed = nil
	k.mu.Unlock()
	if managed == nil {
		return notice.Notice{}
	}
	return mihomo.StopManaged(managed)
}

func (k *kernelAdapter) Observe() domain.KernelObservation {
	k.mu.Lock()
	managed := k.managed
	k.mu.Unlock()

	process := mihomo.ObserveProcess(managed)
	if managed != nil && process.State != domain.ProcessPresentManaged {
		k.mu.Lock()
		if k.managed == managed {
			k.managed = nil
		}
		k.mu.Unlock()
		managed = nil
	}
	return domain.KernelObservation{
		Process: process,
		API:     k.client.Snapshot(),
		Managed: managed,
	}
}

func (k *kernelAdapter) SetMode(mode string) notice.Notice { return k.client.SetMode(mode) }
func (k *kernelAdapter) SetTUN(enable bool) notice.Notice  { return k.client.SetTUN(enable) }
func (k *kernelAdapter) Reload() notice.Notice             { return k.client.Reload() }

// systemProxyAdapter 在系统边界把 registry/notify 错误映射为固定 Notice。
type systemProxyAdapter struct{}

func (systemProxyAdapter) Enabled() bool { return sysproxy.Enabled() }

func (systemProxyAdapter) Enable(port int, bypass []string) notice.Notice {
	if err := sysproxy.Enable(port, bypass); err != nil {
		return notice.New(notice.ProxyEnableFailed)
	}
	return notice.Notice{}
}

func (systemProxyAdapter) Disable() notice.Notice {
	if err := sysproxy.Disable(); err != nil {
		return notice.New(notice.ProxyDisableFailed)
	}
	return notice.Notice{}
}

// clipboardAdapter 在系统边界只交出 bool，固定失败文案由 controller 产生。
type clipboardAdapter struct{}

func (clipboardAdapter) WriteText(text string) bool { return clipboard.WriteText(text) }

// autoStartAdapter 在注册表边界映射固定失败。
type autoStartAdapter struct{}

func (autoStartAdapter) Enabled() bool { return autostart.Enabled() }

func (autoStartAdapter) Set(enabled bool, exePath string) notice.Notice {
	if err := autostart.Set(enabled, exePath); err != nil {
		if enabled {
			return notice.New(notice.AutoStartEnableFailed)
		}
		return notice.New(notice.AutoStartDisableFailed)
	}
	return notice.Notice{}
}

// iconFor 根据状态选择托盘图标。
func iconFor(s state.ViewModel) []byte {
	switch {
	case s.Facts.TunKnown && s.Facts.TunOn:
		return icons.Blue
	case s.Facts.SystemProxy && s.Facts.Kernel.API.Health == domain.APIUsable:
		return icons.Green
	default:
		return icons.Gray
	}
}

// executablePath 返回当前可执行文件路径。
func executablePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return exe
}

// isElevated 判断当前进程是否已提权。
func isElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// instanceRunning 判断是否已有实例在运行。
func instanceRunning() bool {
	name, err := windows.UTF16PtrFromString(mutexName)
	if err != nil {
		return false
	}
	handle, err := windows.OpenMutex(windows.SYNCHRONIZE, false, name)
	if err == nil {
		windows.CloseHandle(handle)
		return true
	}
	// 能打开失败是因为存在但没权限：同样说明已有实例。
	return errors.Is(err, windows.ERROR_ACCESS_DENIED)
}

// acquireInstance 创建单实例互斥量；已有实例时返回 false。
func acquireInstance() (windows.Handle, bool) {
	name, err := windows.UTF16PtrFromString(mutexName)
	if err != nil {
		return 0, true
	}
	handle, err := windows.CreateMutex(nil, false, name)
	if err != nil {
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			return 0, false
		}
		// 互斥量创建失败不应阻止程序运行。
		return 0, true
	}
	return handle, true
}

// relaunchElevated 通过 UAC 以管理员身份重新启动自身。
func relaunchElevated(configPath string) {
	exe, err := os.Executable()
	if err != nil {
		showMessage("mihomo-tray", "无法获取程序路径: "+err.Error())
		return
	}

	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(exe)

	var argsPtr *uint16
	if configPath != "" {
		argsPtr, _ = windows.UTF16PtrFromString(`--config "` + configPath + `"`)
	}

	err = windows.ShellExecute(0, verb, file, argsPtr, nil, windows.SW_SHOWNORMAL)
	if err == nil {
		return
	}
	if errors.Is(err, windows.ERROR_CANCELLED) {
		showMessage("mihomo-tray", "已取消管理员授权。\n修改系统代理和开机自启动需要管理员权限。")
		return
	}
	showMessage("mihomo-tray", "无法以管理员身份启动: "+err.Error())
}

// showMessage 弹出系统消息框。
func showMessage(title, text string) {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString(title)
	_, _ = windows.MessageBox(0, t, c, windows.MB_OK|windows.MB_ICONERROR)
}

// showInfo 弹出一条普通提示框。
func showInfo(title, text string) {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString(title)
	_, _ = windows.MessageBox(0, t, c, windows.MB_OK|windows.MB_ICONINFORMATION)
}
