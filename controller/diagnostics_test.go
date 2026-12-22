package controller

import (
	"strings"
	"sync"
	"testing"
	"time"

	"mihomo-tray/domain"
	"mihomo-tray/notice"
	"mihomo-tray/state"
)

type fakeClipboard struct {
	mu      sync.Mutex
	result  bool
	calls   int
	texts   []string
	entered chan string
	release <-chan struct{}
}

func newFakeClipboard() *fakeClipboard {
	return &fakeClipboard{result: true}
}

func (f *fakeClipboard) WriteText(text string) bool {
	f.mu.Lock()
	f.calls++
	f.texts = append(f.texts, text)
	result, entered, release := f.result, f.entered, f.release
	f.mu.Unlock()
	if entered != nil {
		entered <- text
	}
	if release != nil {
		<-release
	}
	return result
}

func (f *fakeClipboard) setResult(result bool) {
	f.mu.Lock()
	f.result = result
	f.mu.Unlock()
}

func (f *fakeClipboard) block(entered chan string, release <-chan struct{}) {
	f.mu.Lock()
	f.entered = entered
	f.release = release
	f.mu.Unlock()
}

func (f *fakeClipboard) state() (calls int, texts []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls, append([]string(nil), f.texts...)
}

func hasIssue(view state.ViewModel, key state.IssueKey) (notice.Notice, bool) {
	for _, issue := range view.Issues {
		if issue.Key == key {
			return issue.Notice, true
		}
	}
	return notice.Notice{}, false
}

func TestCopyDiagnosticsSuccessShowsWhitelistReportThenExpires(t *testing.T) {
	kernel := readyKernel()
	kernel.obs.API.Mode = notice.ModeDirect
	kernel.obs.API.Tun = true
	proxy := &fakeProxy{enabled: true}
	auto := &fakeAutoStart{enabled: true}
	tc := newTestController(t, kernel, proxy, auto)
	tc.poll.Trigger()
	waitUntil(t, "事实探测完成", func() bool {
		v := tc.poll.Snapshot()
		return v.Facts.SystemProxy && v.Facts.AutoStart && v.Facts.TunOn && v.Facts.Mode == notice.ModeDirect
	})
	tc.poll.ReportError(state.IssueConfig, notice.New(notice.ConfigMissing))
	tc.poll.ReportError(state.IssueReload, notice.New(notice.ReloadFailed))

	tc.c.CopyDiagnostics()
	waitUntil(t, "复制成功提示", func() bool {
		return tc.poll.Snapshot().Success.Code() == notice.DiagnosticsCopied
	})
	calls, texts := tc.clip.state()
	if calls != 1 || len(texts) != 1 {
		t.Fatalf("剪贴板调用 = %d，载荷数 = %d", calls, len(texts))
	}
	wantLines := []string{
		"Mihomo Tray 诊断信息",
		"程序版本：v1.2.3-test",
		`配置文件：C:\Users\example\config.yaml`,
		`内核路径：C:\Apps\mihomo.exe`,
		"内核 PID：未知",
		"内核管理员：未知",
		"当前模式：direct",
		"系统代理：开",
		"TUN：开",
		"开机自启：开",
		"上次问题：" + notice.New(notice.ReloadFailed).Text(),
		"配置读取错误：" + notice.New(notice.ConfigMissing).Text(),
	}
	want := strings.Join(wantLines, "\r\n")
	if texts[0] != want {
		t.Fatalf("剪贴板载荷 =\n%q\n期望\n%q", texts[0], want)
	}
	if strings.Contains(texts[0], "4242") || strings.Contains(texts[0], "管理员：是") {
		t.Fatalf("不得把托盘权限或观测 PID 猜成内核管理员/PID: %q", texts[0])
	}
	v := tc.poll.Snapshot()
	if _, ok := hasIssue(v, state.IssueDiagnostics); ok {
		t.Fatalf("复制成功不应保留诊断问题: %+v", v.Issues)
	}
	if _, ok := hasIssue(v, state.IssueConfig); !ok {
		t.Fatal("复制成功不应清除配置问题")
	}
	if _, ok := hasIssue(v, state.IssueReload); !ok {
		t.Fatal("复制成功不应清除其他问题")
	}
	if v.Success.Text() != "已复制诊断信息" || !v.Success.Valid() {
		t.Fatalf("成功提示 = %+v", v.Success)
	}

	tc.fake.Advance(state.MessageTTL - time.Second)
	if !tc.poll.Snapshot().Success.Valid() {
		t.Fatal("成功提示提前过期")
	}
	tc.fake.Advance(2 * time.Second)
	waitUntil(t, "8 秒后成功提示过期", func() bool { return !tc.poll.Snapshot().Success.Valid() })
	if calls, _ := tc.clip.state(); calls != 1 {
		t.Fatalf("过期不应重写剪贴板，调用次数 = %d", calls)
	}
}

func TestCopyDiagnosticsFailureIsPersistentAndRetrySucceeds(t *testing.T) {
	tc := newTestController(t, &fakeKernel{}, &fakeProxy{}, &fakeAutoStart{})
	tc.clip.setResult(false)
	tc.c.CopyDiagnostics()
	waitUntil(t, "剪贴板失败问题", func() bool {
		_, ok := hasIssue(tc.poll.Snapshot(), state.IssueDiagnostics)
		return ok
	})
	v := tc.poll.Snapshot()
	got, _ := hasIssue(v, state.IssueDiagnostics)
	if got.Code() != notice.ClipboardUnavailable || v.LastError.Code() != notice.ClipboardUnavailable {
		t.Fatalf("问题/最近错误 = %+v / %+v", got, v.LastError)
	}
	if v.Success.Valid() {
		t.Fatalf("失败不应显示成功提示: %+v", v.Success)
	}

	tc.clip.setResult(true)
	tc.c.CopyDiagnostics()
	waitUntil(t, "重试复制成功", func() bool {
		view := tc.poll.Snapshot()
		_, issue := hasIssue(view, state.IssueDiagnostics)
		return view.Success.Code() == notice.DiagnosticsCopied && !issue
	})
	if _, ok := hasIssue(tc.poll.Snapshot(), state.IssueDiagnostics); ok {
		t.Fatal("重试成功后应清除诊断问题")
	}
	calls, texts := tc.clip.state()
	if calls != 2 || len(texts) != 2 || !strings.Contains(texts[1], "配置读取错误：无") {
		t.Fatalf("重试调用 = %d，载荷数 = %d，第二次=%q", calls, len(texts), texts[min(1, len(texts)-1)])
	}
}

func TestCopyDiagnosticsDoesNotBlockMenuOrPublishAfterExit(t *testing.T) {
	tc := newTestController(t, &fakeKernel{}, &fakeProxy{}, &fakeAutoStart{})
	entered := make(chan string)
	release := make(chan struct{})
	defer close(release)
	tc.clip.block(entered, release)

	start := time.Now()
	tc.c.CopyDiagnostics()
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Fatalf("CopyDiagnostics 不应同步阻塞菜单，耗时 %s", elapsed)
	}
	select {
	case text := <-entered:
		if !strings.Contains(text, "Mihomo Tray 诊断信息") {
			t.Fatalf("载荷 = %q", text)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("后台剪贴板写入未开始")
	}
	v := tc.poll.Snapshot()
	if v.Operation != domain.OpIdle || v.Success.Valid() {
		t.Fatalf("写入未完成时不应改变操作态或显示成功: %+v", v)
	}
	if _, ok := hasIssue(v, state.IssueDiagnostics); ok {
		t.Fatal("写入未完成时不应提前报告失败")
	}

	shutdownStart := time.Now()
	tc.c.Shutdown()
	if elapsed := time.Since(shutdownStart); elapsed > 500*time.Millisecond {
		t.Fatalf("剪贴板写入在途不应阻塞退出，耗时 %s", elapsed)
	}
	if v := tc.poll.Snapshot(); v.Operation != domain.OpExiting {
		t.Fatalf("退出态 = %s", v.Operation)
	}

	release <- struct{}{}
	waitUntil(t, "迟到剪贴板写入返回", func() bool {
		calls, _ := tc.clip.state()
		return calls == 1
	})
	time.Sleep(15 * time.Millisecond)
	v = tc.poll.Snapshot()
	if v.Success.Valid() {
		t.Fatalf("退出后的迟到成功不应发布: %+v", v.Success)
	}
	if _, ok := hasIssue(v, state.IssueDiagnostics); ok {
		t.Fatalf("退出后的迟到失败不应发布: %+v", v.Issues)
	}
	if v.Operation != domain.OpExiting {
		t.Fatalf("退出态被迟到结果覆盖: %s", v.Operation)
	}
}

func TestCopyDiagnosticsSerializesConcurrentRequests(t *testing.T) {
	tc := newTestController(t, &fakeKernel{}, &fakeProxy{}, &fakeAutoStart{})
	for i := 0; i < 8; i++ {
		tc.c.CopyDiagnostics()
	}
	waitUntil(t, "并发复制完成", func() bool {
		calls, _ := tc.clip.state()
		return calls == 8
	})
	waitUntil(t, "最后一条成功", func() bool {
		return tc.poll.Snapshot().Success.Code() == notice.DiagnosticsCopied
	})
	if _, ok := hasIssue(tc.poll.Snapshot(), state.IssueDiagnostics); ok {
		t.Fatal("并发复制全成功时不应有诊断问题")
	}
}
