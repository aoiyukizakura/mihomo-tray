package mihomo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	// requestTimeout 是普通 API 调用的上限。
	requestTimeout = 2 * time.Second
	// reloadTimeout 是重载配置的上限：内核会同步重新解析并应用整份配置，
	// 规则较多时实测已超过 2 秒。
	reloadTimeout = 30 * time.Second
)

// Client 是与 mihomo REST API 通信的客户端。
type Client struct {
	BaseURL    string
	Secret     string
	HTTPClient *http.Client
}

// NewClient 创建客户端。addr 形如 "127.0.0.1:9090"，secret 可为空。
func NewClient(addr, secret string) *Client {
	if addr == "" {
		addr = "127.0.0.1:9090"
	}
	return &Client{
		BaseURL: "http://" + addr,
		Secret:  secret,
		HTTPClient: &http.Client{
			Timeout: requestTimeout,
		},
	}
}

// newRequest 构造请求，并统一附加鉴权头。
func (c *Client) newRequest(method, path string, body []byte) (*http.Request, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, c.BaseURL+path, reader)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.Secret)
	}
	return req, nil
}

// do 执行写操作并归一化错误信息。timeout 为 0 时使用默认超时。
func (c *Client) do(method, path string, body []byte, action string, timeout time.Duration) error {
	req, err := c.newRequest(method, path, body)
	if err != nil {
		return fmt.Errorf("%s失败: 创建请求失败: %w", action, err)
	}

	client := c.HTTPClient
	if timeout > 0 {
		client = &http.Client{Timeout: timeout}
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%s失败: API 请求失败: %w", action, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNoContent {
		return nil
	}

	respBody, _ := io.ReadAll(resp.Body)
	return fmt.Errorf("%s失败 (状态码 %d): %s", action, resp.StatusCode, strings.TrimSpace(string(respBody)))
}

// configResponse 只取快照需要的字段。
type configResponse struct {
	Mode string `json:"mode"`
	Tun  struct {
		Enable bool `json:"enable"`
	} `json:"tun"`
}

// Snapshot 用一次 GET /configs 同时得到存活状态、代理模式与 TUN 状态。
func (c *Client) Snapshot() (alive bool, mode string, tun bool) {
	req, err := c.newRequest(http.MethodGet, "/configs", nil)
	if err != nil {
		return false, "unknown", false
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return false, "unknown", false
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false, "unknown", false
	}

	var cfg configResponse
	if err := json.NewDecoder(resp.Body).Decode(&cfg); err != nil {
		return false, "unknown", false
	}

	mode = cfg.Mode
	if mode == "" {
		mode = "unknown"
	}
	return true, mode, cfg.Tun.Enable
}

var validModes = map[string]bool{
	"rule":   true,
	"global": true,
	"direct": true,
}

// SetMode 切换代理模式，仅接受 rule/global/direct。
func (c *Client) SetMode(mode string) error {
	if !validModes[mode] {
		return fmt.Errorf("未知代理模式: %q", mode)
	}
	body, err := json.Marshal(map[string]string{"mode": mode})
	if err != nil {
		return fmt.Errorf("切换代理模式失败: 序列化请求失败: %w", err)
	}
	return c.do(http.MethodPatch, "/configs", body, "切换代理模式", 0)
}

// SetTUN 开启或关闭 TUN。
func (c *Client) SetTUN(enable bool) error {
	body, err := json.Marshal(map[string]interface{}{
		"tun": map[string]interface{}{"enable": enable},
	})
	if err != nil {
		return fmt.Errorf("切换 TUN 失败: 序列化请求失败: %w", err)
	}
	return c.do(http.MethodPatch, "/configs", body, "切换 TUN", 0)
}

// Reload 触发 mihomo 重载 config.yaml。
//
// 两处 mihomo 行为需要兼容：
//  1. PUT /configs 会强制解析请求体，空 body 被判为非法（400 "Body invalid"），
//     必须显式发送一个空 JSON 对象；
//  2. 重载会同步重新解析并应用整份配置，实测耗时已超过 2 秒，需放宽超时。
func (c *Client) Reload() error {
	return c.do(http.MethodPut, "/configs?force=true", []byte("{}"), "重载配置", reloadTimeout)
}
