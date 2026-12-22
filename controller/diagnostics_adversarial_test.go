package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mihomo-tray/config"
	"mihomo-tray/mihomo"
	"mihomo-tray/notice"
	"mihomo-tray/state"
)

// assertNoLeak 同时检查受控问题、最近错误与最终剪贴板载荷，避免只测格式化而漏掉边界。
func assertNoLeak(t *testing.T, tc *testController, forbidden ...string) string {
	t.Helper()
	view := tc.poll.Snapshot()
	texts := []string{view.LastError.Text()}
	for _, issue := range view.Issues {
		texts = append(texts, issue.Notice.Text())
	}
	for _, text := range texts {
		for _, secret := range forbidden {
			if strings.Contains(text, secret) {
				t.Fatalf("受控 Notice 泄露了原始输入 %q: %q", secret, text)
			}
		}
	}
	tc.c.CopyDiagnostics()
	waitUntil(t, "诊断复制完成", func() bool {
		calls, _ := tc.clip.state()
		return calls == 1 && tc.poll.Snapshot().Success.Code() == notice.DiagnosticsCopied
	})
	_, payloads := tc.clip.state()
	if len(payloads) != 1 {
		t.Fatalf("剪贴板载荷数 = %d", len(payloads))
	}
	for _, secret := range forbidden {
		if strings.Contains(payloads[0], secret) {
			t.Fatalf("诊断载荷泄露 %q: %q", secret, payloads[0])
		}
	}
	return payloads[0]
}

func TestDiagnosticPayloadExcludesAdversarialConfigAndHTTPInputs(t *testing.T) {
	t.Run("bad yaml root and inline secret", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			content string
			secrets []string
		}{
			{"root scalar", "TOP-SECRET-ROOT-91f6", []string{"TOP-SECRET-ROOT-91f6"}},
			{"broken flow", "secret: [TOP-SECRET-FRAGMENT-a1b2", []string{"TOP-SECRET-FRAGMENT-a1b2"}},
			{"malformed secret line", "secret: TOP-SECRET-YAML-22\nmixed-port: [", []string{"TOP-SECRET-YAML-22"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "config.yaml")
				if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
					t.Fatal(err)
				}
				_, failure := config.Load(path)
				if !failure.Valid() {
					t.Fatal("恶意 YAML 应返回受控配置错误")
				}
				ctrl := newTestController(t, &fakeKernel{}, &fakeProxy{}, &fakeAutoStart{})
				ctrl.c.ReportConfigFailure(failure)
				payload := assertNoLeak(t, ctrl, tc.secrets...)
				if !strings.Contains(payload, "配置读取错误："+failure.Text()) {
					t.Fatalf("载荷缺少受控配置错误: %q", payload)
				}
			})
		}
	})

	t.Run("http errors echo bearer secret", func(t *testing.T) {
		for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusInternalServerError} {
			t.Run(fmt.Sprintf("status_%d", status), func(t *testing.T) {
				const rawMarker = "RAW-ECHO-BODY-7c1"
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(status)
					_, _ = fmt.Fprintf(w, "%s authorization=%s", rawMarker, r.Header.Get("Authorization"))
				}))
				defer server.Close()
				secret := fmt.Sprintf("TOP-SECRET-BEARER-%d", status)
				client := mihomo.NewClient(strings.TrimPrefix(server.URL, "http://"), secret)
				got := client.Reload()
				if !got.Valid() {
					t.Fatalf("HTTP %d 应返回受控失败: %+v", status, got)
				}
				ctrl := newTestController(t, &fakeKernel{}, &fakeProxy{}, &fakeAutoStart{})
				ctrl.poll.ReportError(state.IssueReload, got)
				payload := assertNoLeak(t, ctrl, secret, rawMarker)
				if !strings.Contains(payload, "上次问题："+got.Text()) {
					t.Fatalf("载荷缺少受控最近错误: %q", payload)
				}
			})
		}
	})

	t.Run("configured empty and one-character secrets", func(t *testing.T) {
		for _, secret := range []string{"", "q"} {
			t.Run(fmt.Sprintf("length_%d", len(secret)), func(t *testing.T) {
				const rawMarker = "RAW-SECRET-CHECK-5d8"
				auths := make(chan string, 1)
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					auths <- r.Header.Get("Authorization")
					w.WriteHeader(http.StatusInternalServerError)
					_, _ = fmt.Fprintf(w, "%s authorization=%s", rawMarker, r.Header.Get("Authorization"))
				}))
				defer server.Close()
				content := fmt.Sprintf("external-controller: %s\nsecret: %q\n",
					strings.TrimPrefix(server.URL, "http://"), secret)
				path := filepath.Join(t.TempDir(), "config.yaml")
				if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
				cfg, failure := config.Load(path)
				if failure.Valid() || cfg.Secret != secret {
					t.Fatalf("配置加载失败或 secret 不符: notice=%+v secret=%q", failure, cfg.Secret)
				}
				got := mihomo.NewClient(cfg.ControllerAddr, cfg.Secret).Reload()
				if !got.Valid() {
					t.Fatal("500 应返回受控失败")
				}
				wantAuth := ""
				if secret != "" {
					wantAuth = "Bearer " + secret
				}
				if auth := <-auths; auth != wantAuth {
					t.Fatalf("secret 长度 %d 的 Authorization 头不符", len(secret))
				}
				ctrl := newTestController(t, &fakeKernel{}, &fakeProxy{}, &fakeAutoStart{})
				ctrl.poll.ReportError(state.IssueReload, got)
				forbidden := []string{rawMarker}
				if secret != "" {
					forbidden = append(forbidden, secret)
				}
				assertNoLeak(t, ctrl, forbidden...)
			})
		}
	})

	t.Run("controller address with userinfo and query", func(t *testing.T) {
		const userSecret = "TOP-SECRET-USERINFO-c3a"
		const querySecret = "TOP-SECRET-QUERY-e42"
		path := filepath.Join(t.TempDir(), "config.yaml")
		content := fmt.Sprintf("external-controller: \"http://alice:%s@127.0.0.1:1?token=%s\"\n", userSecret, querySecret)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, failure := config.Load(path)
		if failure.Valid() {
			t.Fatalf("地址应被加载但不原样用于报告: %+v", failure)
		}
		problem := mihomo.NewClient(cfg.ControllerAddr, cfg.Secret).Snapshot().Problem
		if !problem.Valid() {
			t.Fatal("不可达/非法控制器地址应产生受控问题")
		}
		ctrl := newTestController(t, &fakeKernel{}, &fakeProxy{}, &fakeAutoStart{})
		ctrl.poll.ReportError(state.IssueReload, problem)
		assertNoLeak(t, ctrl, userSecret, querySecret)
	})
}
