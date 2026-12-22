package mihomo

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
		if got := r.Header.Get("Authorization"); got != "Bearer secret-value" {
			t.Errorf("Authorization = %q", got)
		}
		json.NewEncoder(w).Encode(map[string]interface{}{
			"mode": "global",
			"tun":  map[string]bool{"enable": true},
		})
	})

	alive, mode, tun := client.Snapshot()
	if !alive || mode != "global" || !tun {
		t.Errorf("Snapshot() = (%v, %q, %v), 期望 (true, global, true)", alive, mode, tun)
	}
}

func TestSnapshotUnauthorizedIsNotAlive(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})

	if alive, mode, tun := client.Snapshot(); alive || mode != "unknown" || tun {
		t.Errorf("Snapshot() = (%v, %q, %v), 期望 (false, unknown, false)", alive, mode, tun)
	}
}

func TestSetModeRejectsUnknownMode(t *testing.T) {
	client := NewClient("127.0.0.1:1", "")
	if err := client.SetMode("turbo"); err == nil {
		t.Fatal("未知模式应返回错误")
	}
}

func TestSetModeSendsPatch(t *testing.T) {
	var gotMethod string
	var body map[string]interface{}
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.WriteHeader(http.StatusNoContent)
	})

	if err := client.SetMode("direct"); err != nil {
		t.Fatalf("SetMode() 返回错误: %v", err)
	}
	if gotMethod != http.MethodPatch {
		t.Errorf("method = %q, 期望 PATCH", gotMethod)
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

	if err := client.SetTUN(true); err != nil {
		t.Fatalf("SetTUN() 返回错误: %v", err)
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
		w.WriteHeader(http.StatusNoContent)
	})

	if err := client.Reload(); err != nil {
		t.Fatalf("Reload() 返回错误: %v", err)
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

	if err := client.Reload(); err != nil {
		t.Fatalf("Reload() 返回错误: %v", err)
	}
	if string(body) != "{}" {
		t.Errorf("body = %q, 期望 {}", string(body))
	}
	if contentType != "application/json" {
		t.Errorf("Content-Type = %q, 期望 application/json", contentType)
	}
}

func TestDoReportsStatusCode(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad request", http.StatusBadRequest)
	})

	err := client.SetMode("rule")
	if err == nil || !strings.Contains(err.Error(), "400") {
		t.Errorf("err = %v, 期望包含状态码 400", err)
	}
}
