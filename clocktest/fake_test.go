package clocktest

import (
	"testing"
	"time"
)

func TestFakeAfterFiresOnlyWhenDue(t *testing.T) {
	start := time.Unix(100, 0)
	f := New(start)
	ch := f.After(8 * time.Second)
	f.Advance(8*time.Second - time.Millisecond)
	select {
	case got := <-ch:
		t.Fatalf("timer fired early: %v", got)
	default:
	}
	f.Advance(time.Millisecond)
	select {
	case got := <-ch:
		if !got.Equal(start.Add(8 * time.Second)) {
			t.Fatalf("fired at %v", got)
		}
	default:
		t.Fatal("timer did not fire")
	}
	if immediate := f.After(0); (<-immediate) != f.Now() {
		t.Fatal("zero delay should fire synchronously at now")
	}
	before := f.Now()
	f.Advance(-time.Second)
	if !f.Now().Equal(before) {
		t.Fatal("negative advance must not rewind")
	}
}

func TestFakeTickerSupportsStopAndCoalesces(t *testing.T) {
	f := New(time.Unix(200, 0))
	ch, stop := f.NewTicker(time.Second)
	f.Advance(999 * time.Millisecond)
	select {
	case tick := <-ch:
		t.Fatalf("ticker fired early: %v", tick)
	default:
	}
	f.Advance(time.Millisecond)
	first := <-ch
	if !first.Equal(time.Unix(201, 0)) {
		t.Fatalf("first tick = %v", first)
	}
	f.Advance(3500 * time.Millisecond)
	second := <-ch
	if !second.After(first) || !second.Equal(time.Unix(202, 0)) {
		t.Fatalf("coalesced tick = %v", second)
	}
	stop()
	stop() // 可重复停止。
	f.Advance(10 * time.Second)
	select {
	case tick := <-ch:
		t.Fatalf("stopped ticker fired: %v", tick)
	default:
	}
}
