// Package state 周期性探测 mihomo 与系统代理状态，并通知订阅者。
package state

import (
	"sync"
	"time"
)

// MessageTTL 是菜单里瞬时消息的存活时间。
const MessageTTL = 8 * time.Second

// Probe 返回一次探测结果：(内核是否运行, 代理模式, 系统代理是否开启, 是否 TUN)。
// 探测失败时应返回零值，而不是报错。
type Probe func() (running bool, mode string, sysProxyOn bool, tun bool)

// AppState 是探测得到的快照。
type AppState struct {
	MihomoRunning  bool
	MihomoMode     string
	SystemProxy    bool
	TunMode        bool
	AutoStart      bool
	Message        string
	MessageIsError bool
}

// Handler 在每次状态变化时被调用。
type Handler func(AppState)

// Poller 周期探测并广播状态，并承载菜单里的瞬时消息。
type Poller struct {
	mu        sync.Mutex
	probe     Probe
	handler   Handler
	state     AppState
	message   string
	msgIsErr  bool
	msgExpiry time.Time

	stopCh chan struct{}
	once   sync.Once

	// autoStart 由外部注入，避免 state 依赖注册表实现。
	autoStart func() bool

	// now 是测试接缝，生产环境为 time.Now。
	now func() time.Time
}

// NewPoller 创建 Poller。
func NewPoller(probe Probe, handler Handler) *Poller {
	return &Poller{
		probe:     probe,
		handler:   handler,
		autoStart: func() bool { return false },
		state: AppState{
			MihomoMode: "unknown",
		},
		stopCh: make(chan struct{}),
		now:    time.Now,
	}
}

// SetAutoStartReader 注入开机自启动状态读取函数。
func (p *Poller) SetAutoStartReader(f func() bool) {
	if f == nil {
		f = func() bool { return false }
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.autoStart = f
}

// SetProbe 替换探测函数。
func (p *Poller) SetProbe(probe Probe) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.probe = probe
}

// SetHandler 替换状态回调。
func (p *Poller) SetHandler(handler Handler) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.handler = handler
}

// Snapshot 返回最近一次状态快照（不含已过期的消息）。
func (p *Poller) Snapshot() AppState {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.snapshotLocked()
}

// Notify 设置一条瞬时消息；isError 决定菜单里是否用 ❌ 前缀。
func (p *Poller) Notify(msg string, isError bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.message = msg
	p.msgIsErr = isError
	p.msgExpiry = p.now().Add(MessageTTL)
	handler := p.handler
	state := p.snapshotLocked()

	if handler != nil {
		handler(state)
	}
}

// Start 立即同步探测一次，然后启动周期探测。
//
// 先同步探测，保证 main 拿到 UI 之前状态已经就绪（回调此时为空操作）。
func (p *Poller) Start(interval time.Duration) {
	p.poll()

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				p.poll()
			case <-p.stopCh:
				return
			}
		}
	}()
}

// Stop 停止周期探测，可重复调用。
func (p *Poller) Stop() {
	p.once.Do(func() { close(p.stopCh) })
}

// poll 执行一次探测并广播。
func (p *Poller) poll() {
	p.mu.Lock()
	probe := p.probe
	p.mu.Unlock()

	running, mode, sysProxyOn, tun := probe()

	p.mu.Lock()
	p.state.MihomoRunning = running
	p.state.MihomoMode = mode
	p.state.SystemProxy = sysProxyOn
	p.state.TunMode = tun
	handler := p.handler
	state := p.snapshotLocked()
	p.mu.Unlock()

	if handler != nil {
		handler(state)
	}
}

// Trigger 立即刷新一次状态。
func (p *Poller) Trigger() {
	p.poll()
}

// snapshotLocked 组装对外快照，并清掉已过期的消息。调用方需持有写锁。
func (p *Poller) snapshotLocked() AppState {
	msg, msgErr := "", false
	if p.message != "" {
		if p.now().Before(p.msgExpiry) {
			msg, msgErr = p.message, p.msgIsErr
		} else {
			p.message = ""
		}
	}

	s := p.state
	if p.autoStart != nil {
		s.AutoStart = p.autoStart()
	}
	s.Message = msg
	s.MessageIsError = msgErr
	return s
}
