package sysproxy

import (
	"reflect"
	"strings"
	"testing"
)

func TestBuildBypass(t *testing.T) {
	got := BuildBypass([]string{"*.example.com", " local.test ", ""})
	want := []string{"*.example.com", "local.test", "<local>"}
	parts := strings.Split(got, ";")
	if !reflect.DeepEqual(parts, want) {
		t.Errorf("BuildBypass = %v, 期望 %v", parts, want)
	}
}

func TestBuildBypassAlwaysAppendsLocal(t *testing.T) {
	if got := BuildBypass(nil); got != "<local>" {
		t.Errorf("BuildBypass(nil) = %q, 期望 <local>", got)
	}
}

func TestBuildBypassDoesNotMutateInput(t *testing.T) {
	in := []string{"a.test"}
	BuildBypass(in)
	if !reflect.DeepEqual(in, []string{"a.test"}) {
		t.Errorf("BuildBypass 修改了入参: %v", in)
	}
}
