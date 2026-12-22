package state

import (
	"testing"
	"time"
)

func TestTriggerBroadcastsProbeResult(t *testing.T) {
	var got AppState
	p := NewPoller(
		func() (bool, string, bool, bool) { return true, "rule", true, false },
		func(s AppState) { got = s },
	)

	p.Trigger()

	if !got.MihomoRunning {
		t.Error("MihomoRunning 应为 true")
	}
	if got.MihomoMode != "rule" {
		t.Errorf("MihomoMode = %q", got.MihomoMode)
	}
	if !got.SystemProxy {
		t.Error("SystemProxy 应为 true")
	}
	if got.TunMode {
		t.Error("TunMode 应为 false")
	}
}

func TestNotifyMessageExpires(t *testing.T) {
	base := time.Now()
	p := NewPoller(nil, nil)
	p.now = func() time.Time { return base }

	calls := 0
	p.SetHandler(func(AppState) { calls++ })

	p.Notify("系统代理 已开启", false)
	if s := p.Snapshot(); s.Message != "系统代理 已开启" || s.MessageIsError {
		t.Fatalf("Snapshot 消息 = %q err=%v", s.Message, s.MessageIsError)
	}
	if calls != 1 {
		t.Fatalf("Notify 应广播一次, 实际 %d", calls)
	}

	// 未过期时消息仍在。
	p.now = func() time.Time { return base.Add(MessageTTL / 2) }
	if s := p.Snapshot(); s.Message == "" {
		t.Fatal("消息不应提前过期")
	}

	// 过期后消息被清除，且不会再广播。
	p.now = func() time.Time { return base.Add(MessageTTL + time.Second) }
	if s := p.Snapshot(); s.Message != "" {
		t.Fatalf("消息应已过期, 实际 %q", s.Message)
	}
	if calls != 1 {
		t.Errorf("过期清理不应广播, 实际调用 %d 次", calls)
	}
}

func TestNotifyErrorMessage(t *testing.T) {
	p := NewPoller(nil, nil)
	p.Notify("操作失败", true)
	s := p.Snapshot()
	if !s.MessageIsError || s.Message != "操作失败" {
		t.Fatalf("Snapshot = %+v", s)
	}
}

func TestStopIsIdempotent(t *testing.T) {
	p := NewPoller(nil, nil)
	p.Stop()
	p.Stop()
}

func TestAutoStartReaderInjected(t *testing.T) {
	p := NewPoller(nil, nil)
	if p.Snapshot().AutoStart {
		t.Fatal("默认应视为未开启")
	}

	p.SetAutoStartReader(func() bool { return true })
	if !p.Snapshot().AutoStart {
		t.Fatal("应读取注入的 true")
	}

	p.SetAutoStartReader(nil)
	if p.Snapshot().AutoStart {
		t.Fatal("nil reader 应回退为 false")
	}
}
