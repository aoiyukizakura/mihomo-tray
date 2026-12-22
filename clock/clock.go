// Package clock 提供可注入的时间与等待接缝。
package clock

import "time"

// Clock 只暴露业务需要的读取时间、一次性等待和周期滴答能力。
type Clock interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
	NewTicker(d time.Duration) (<-chan time.Time, func())
}

// Real 是生产环境使用的系统时钟。
type Real struct{}

func (Real) Now() time.Time { return time.Now() }

func (Real) After(d time.Duration) <-chan time.Time { return time.After(d) }

func (Real) NewTicker(d time.Duration) (<-chan time.Time, func()) {
	t := time.NewTicker(d)
	return t.C, t.Stop
}

// Or 在未注入时回退到系统时钟。
func Or(c Clock) Clock {
	if c == nil {
		return Real{}
	}
	return c
}
