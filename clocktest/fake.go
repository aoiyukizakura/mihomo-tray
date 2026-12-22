// Package clocktest 提供受控的假时钟，仅用于测试。
package clocktest

import (
	"sync"
	"time"
)

type timer struct {
	deadline time.Time
	ch       chan time.Time
}

type ticker struct {
	interval time.Duration
	next     time.Time
	ch       chan time.Time
	stopped  bool
}

// Fake 手动推进时间；After 和周期滴答在跨越截止时间时触发。
type Fake struct {
	mu      sync.Mutex
	now     time.Time
	timers  []*timer
	tickers []*ticker
}

func New(start time.Time) *Fake { return &Fake{now: start} }

func (f *Fake) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *Fake) After(d time.Duration) <-chan time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := make(chan time.Time, 1)
	if d <= 0 {
		ch <- f.now
		return ch
	}
	f.timers = append(f.timers, &timer{deadline: f.now.Add(d), ch: ch})
	return ch
}

func (f *Fake) NewTicker(d time.Duration) (<-chan time.Time, func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := make(chan time.Time, 1)
	if d <= 0 {
		d = time.Nanosecond
	}
	t := &ticker{interval: d, next: f.now.Add(d), ch: ch}
	f.tickers = append(f.tickers, t)
	stop := func() {
		f.mu.Lock()
		t.stopped = true
		f.mu.Unlock()
	}
	return ch, stop
}

// Advance 推进时钟并触发到期的等待器；应在可控的测试步骤中调用。
func (f *Fake) Advance(d time.Duration) {
	if d < 0 {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)

	remaining := f.timers[:0]
	for _, t := range f.timers {
		if !t.deadline.After(f.now) {
			t.ch <- f.now
		} else {
			remaining = append(remaining, t)
		}
	}
	f.timers = remaining

	for _, t := range f.tickers {
		if t.stopped {
			continue
		}
		for !t.next.After(f.now) {
			select {
			case t.ch <- t.next:
			default:
			}
			t.next = t.next.Add(t.interval)
		}
	}
	kept := f.tickers[:0]
	for _, t := range f.tickers {
		if !t.stopped {
			kept = append(kept, t)
		}
	}
	f.tickers = kept
}
