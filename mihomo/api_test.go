package mihomo

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"mihomo-tray/domain"
	"mihomo-tray/notice"
)

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	addr := strings.TrimPrefix(server.URL, "http://")
	return NewClient(addr, "secret-value")
}

func TestSnapshot(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/configs" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer secret-value" {
			t.Errorf("Authorization = %q", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"mode":   "global",
			"tun":    map[string]bool{"enable": true},
			"secret": "must-not-enter-state",
		})
	})

	observedAt := time.Unix(1234567890, 0)
	client.Now = func() time.Time { return observedAt }
	got := client.Snapshot()
	if got.Health != domain.APIUsable || got.Mode != notice.ModeGlobal || !got.Tun || got.Problem.Valid() {
		t.Fatalf("Snapshot() = %+v", got)
	}
	if !got.ObservedAt.Equal(observedAt) {
		t.Fatalf("ObservedAt = %v, want %v", got.ObservedAt, observedAt)
	}
}

func TestSnapshotClassifiesWithoutRawBody(t *testing.T) {
	cases := []struct {
		name   string
		status int
		health domain.APIHealth
		code   notice.Code
	}{
		{"unauthorized", http.StatusUnauthorized, domain.APIAuthFailed, notice.APIAuthFailed},
		{"forbidden", http.StatusForbidden, domain.APIAuthFailed, notice.APIAuthFailed},
		{"server error", http.StatusServiceUnavailable, domain.APIUnresponsive, notice.APIServerError},
		{"unexpected", http.StatusTeapot, domain.APIUnresponsive, notice.APIUnexpectedStatus},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "TOP-SECRET-BODY token=abc", tc.status)
			})
			got := client.Snapshot()
			if got.Health != tc.health || got.Problem.Code() != tc.code {
				t.Fatalf("got = %+v", got)
			}
			if strings.Contains(got.Problem.Text(), "SECRET") || strings.Contains(got.Problem.Text(), "abc") {
				t.Fatalf("原始响应体进入 Notice: %q", got.Problem.Text())
			}
			if got.Mode != notice.ModeUnknown || got.Tun {
				t.Fatalf("失败观测不得伪造模式/TUN: %+v", got)
			}
			if got.ObservedAt.IsZero() || time.Since(got.ObservedAt) > time.Minute {
				t.Fatalf("失败观测也必须带完成时间: %+v", got)
			}
		})
	}
}

func TestSnapshotRejectsInvalidOversizeAndRedirect(t *testing.T) {
	t.Run("invalid json", func(t *testing.T) {
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, "{TOP-SECRET")
		})
		got := client.Snapshot()
		if got.Health != domain.APIUnresponsive || got.Problem.Code() != notice.APIBadResponse {
			t.Fatalf("got = %+v", got)
		}
	})
	t.Run("oversize", func(t *testing.T) {
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"mode":"rule","padding":"` + strings.Repeat("x", maxAPIResponseBytes) + `"}`))
		})
		got := client.Snapshot()
		if got.Problem.Code() != notice.APIBadResponse {
			t.Fatalf("got = %+v", got)
		}
	})
	t.Run("redirect not followed", func(t *testing.T) {
		followed := false
		target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			followed = true
			_, _ = io.WriteString(w, `{"mode":"rule"}`)
		}))
		defer target.Close()
		client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, target.URL, http.StatusFound)
		})
		if got := client.Snapshot(); got.Health != domain.APIUnresponsive || got.Problem.Code() != notice.APIUnexpectedStatus {
			t.Fatalf("got = %+v", got)
		}
		if failure := client.SetMode("rule"); failure.Code() != notice.APIUnexpectedStatus {
			t.Fatalf("SetMode notice = %+v", failure)
		}
		if followed {
			t.Fatal("客户端跟随了重定向")
		}
	})
}

func TestSnapshotTimeoutIsControlled(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	})
	client.HTTPClient.Timeout = 15 * time.Millisecond
	got := client.Snapshot()
	if got.Health != domain.APIUnresponsive || got.Problem.Code() != notice.APITimeout {
		t.Fatalf("got = %+v", got)
	}
}

func TestConnectionRefusedIsUnresponsiveNotAbsent(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	client := NewClient(addr, "")
	// 连接拒绝是传输层的受控分类，不能从一次 API 失败推断进程状态。
	got := client.Snapshot()
	if got.Health != domain.APIUnresponsive || got.Problem.Code() != notice.APIUnreachable {
		t.Fatalf("Snapshot() = %+v", got)
	}
	if got.Mode != notice.ModeUnknown || got.Tun || got.ObservedAt.IsZero() {
		t.Fatalf("拒绝连接不得伪造模式/TUN/时间: %+v", got)
	}
	if failure := client.SetMode("rule"); failure.Code() != notice.APIUnreachable {
		t.Fatalf("SetMode notice = %+v", failure)
	}
}

func TestSetModeRejectsUnknownMode(t *testing.T) {
	called := false
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
	})
	if got := client.SetMode("turbo"); got.Code() != notice.ModeChangeFailed {
		t.Fatalf("notice = %+v", got)
	}
	if called {
		t.Fatal("未知模式不应发出请求")
	}
}

func TestSetModeSendsPatch(t *testing.T) {
	var gotMethod, gotPath string
	var body map[string]interface{}
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.WriteHeader(http.StatusNoContent)
	})

	if failure := client.SetMode("direct"); failure.Valid() {
		t.Fatalf("SetMode() 返回错误: %+v", failure)
	}
	if gotMethod != http.MethodPatch || gotPath != "/configs" {
		t.Errorf("request = %q %q", gotMethod, gotPath)
	}
	if body["mode"] != "direct" {
		t.Errorf("body = %v", body)
	}
}

func TestSetTUN(t *testing.T) {
	var body map[string]interface{}
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.WriteHeader(http.StatusNoContent)
	})

	if failure := client.SetTUN(true); failure.Valid() {
		t.Fatalf("SetTUN() 返回错误: %+v", failure)
	}
	tun, _ := body["tun"].(map[string]interface{})
	if tun["enable"] != true {
		t.Errorf("body = %v", body)
	}
}

func TestReloadUsesForceFlag(t *testing.T) {
	var gotQuery string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		if r.Method != http.MethodPut {
			t.Errorf("method = %s", r.Method)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	if failure := client.Reload(); failure.Valid() {
		t.Fatalf("Reload() 返回错误: %+v", failure)
	}
	if gotQuery != "force=true" {
		t.Errorf("query = %q, 期望 force=true", gotQuery)
	}
}

// mihomo 的 PUT /configs 会强制解析 body，空 body 返回 400 "Body invalid"。
func TestReloadSendsJSONBody(t *testing.T) {
	var body []byte
	var contentType string
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		contentType = r.Header.Get("Content-Type")
		w.WriteHeader(http.StatusNoContent)
	})

	if failure := client.Reload(); failure.Valid() {
		t.Fatalf("Reload() 返回错误: %+v", failure)
	}
	if string(body) != "{}" {
		t.Errorf("body = %q, 期望 {}", string(body))
	}
	if contentType != "application/json" {
		t.Errorf("Content-Type = %q, 期望 application/json", contentType)
	}
}

func TestDoReportsStatusWithoutRawResponse(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "TOP-SECRET bad request", http.StatusBadRequest)
	})

	got := client.SetMode("rule")
	if got.Code() != notice.APIUnexpectedStatus || !strings.Contains(got.Text(), "400") {
		t.Errorf("notice = %+v (%q)", got, got.Text())
	}
	if strings.Contains(got.Text(), "SECRET") {
		t.Errorf("响应体进入 Notice: %q", got.Text())
	}
}
