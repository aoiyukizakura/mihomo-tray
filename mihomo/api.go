package mihomo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"mihomo-tray/domain"
	"mihomo-tray/internal/loopback"
	"mihomo-tray/notice"
)

const (
	// requestTimeout 是普通 API 调用的上限。
	requestTimeout = 2 * time.Second
	// reloadTimeout 是重载配置的上限：内核会同步重新解析并应用整份配置。
	reloadTimeout = 30 * time.Second
	// maxAPIResponseBytes 限制只读探针可消费的响应体，不把任意长度内容读进内存。
	maxAPIResponseBytes = 1 << 20
)

// Client 是与 mihomo REST API 通信的客户端。
type Client struct {
	BaseURL    string
	Secret     string
	HTTPClient *http.Client
	// Now 是观测时间接缝；为空时使用系统时钟。
	Now func() time.Time
	// ReloadTimeout 是单次重载请求的上限；零值使用默认 30 秒。
	ReloadTimeout time.Duration
}

// NewClient 创建客户端。addr 形如 "127.0.0.1:9090"，secret 可为空。
func NewClient(addr, secret string) *Client {
	addr, _ = loopback.Normalize(addr)
	return &Client{
		BaseURL: "http://" + addr,
		Secret:  secret,
		HTTPClient: &http.Client{
			Timeout: requestTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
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
	if !isLoopbackTarget(req) {
		return nil, errors.New("mihomo api only allows loopback http")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.Secret)
	}
	return req, nil
}

// isLoopbackTarget 在附加任何凭据之前拒绝非环回目标，也不允许 URL 内嵌凭据。
func isLoopbackTarget(req *http.Request) bool {
	if req == nil || req.URL == nil || req.URL.User != nil {
		return false
	}
	return strings.EqualFold(req.URL.Scheme, "http") && loopback.IsLoopbackHost(req.URL.Hostname())
}

// httpClient 返回拒绝重定向的副本，避免把凭据或任何写方法带到别的主机。
func (c *Client) httpClient(timeout time.Duration) *http.Client {
	base := c.HTTPClient
	if base == nil {
		base = &http.Client{Timeout: requestTimeout}
	}
	clone := *base
	clone.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	if timeout > 0 {
		clone.Timeout = timeout
	}
	return &clone
}

// do 执行写操作并只在边界内映射为固定 Notice；响应体不进入返回值。
func (c *Client) do(method, path string, body []byte, timeout time.Duration) notice.Notice {
	req, err := c.newRequest(method, path, body)
	if err != nil {
		return notice.New(notice.APIUnreachable)
	}
	resp, err := c.httpClient(timeout).Do(req)
	if err != nil {
		if isTimeout(err) {
			return notice.New(notice.APITimeout)
		}
		return notice.New(notice.APIUnreachable)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNoContent {
		return notice.Notice{}
	}
	return noticeForStatus(resp.StatusCode)
}

func isTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func noticeForStatus(status int) notice.Notice {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return notice.New(notice.APIAuthFailed)
	}
	if status >= 500 {
		return notice.WithStatus(notice.APIServerError, status)
	}
	return notice.WithStatus(notice.APIUnexpectedStatus, status)
}

// configResponse 只取快照需要的字段。
type configResponse struct {
	Mode string `json:"mode"`
	Tun  struct {
		Enable bool `json:"enable"`
	} `json:"tun"`
}

func unresponsive(problem notice.Notice) domain.APIObservation {
	return domain.APIObservation{
		Health:  domain.APIUnresponsive,
		Mode:    notice.ModeUnknown,
		Problem: problem,
	}
}

func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

// Snapshot 执行一次有界 GET /configs，并分别报告 API 健康与安全的模式/TUN。
func (c *Client) Snapshot() (obs domain.APIObservation) {
	defer func() { obs.ObservedAt = c.now() }()

	req, err := c.newRequest(http.MethodGet, "/configs", nil)
	if err != nil {
		return unresponsive(notice.New(notice.APIUnreachable))
	}

	resp, err := c.httpClient(0).Do(req)
	if err != nil {
		if isTimeout(err) {
			return unresponsive(notice.New(notice.APITimeout))
		}
		return unresponsive(notice.New(notice.APIUnreachable))
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return domain.APIObservation{
			Health:  domain.APIAuthFailed,
			Mode:    notice.ModeUnknown,
			Problem: notice.New(notice.APIAuthFailed),
		}
	default:
		return unresponsive(noticeForStatus(resp.StatusCode))
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseBytes+1))
	if err != nil {
		if isTimeout(err) {
			return unresponsive(notice.New(notice.APITimeout))
		}
		return unresponsive(notice.New(notice.APIUnreachable))
	}
	if len(data) > maxAPIResponseBytes {
		return unresponsive(notice.New(notice.APIBadResponse))
	}

	var cfg configResponse
	if err := json.Unmarshal(data, &cfg); err != nil {
		return unresponsive(notice.New(notice.APIBadResponse))
	}
	return domain.APIObservation{
		Health: domain.APIUsable,
		Mode:   notice.ParseMode(cfg.Mode),
		Tun:    cfg.Tun.Enable,
	}
}

// SetMode 切换代理模式，仅接受 rule/global/direct。
func (c *Client) SetMode(mode string) notice.Notice {
	parsed := notice.ParseMode(mode)
	if parsed == notice.ModeUnknown {
		return notice.New(notice.ModeChangeFailed)
	}
	body, err := json.Marshal(map[string]string{"mode": string(parsed)})
	if err != nil {
		return notice.New(notice.ModeChangeFailed)
	}
	return c.do(http.MethodPatch, "/configs", body, 0)
}

// SetTUN 开启或关闭 TUN。
func (c *Client) SetTUN(enable bool) notice.Notice {
	body, err := json.Marshal(map[string]interface{}{
		"tun": map[string]interface{}{"enable": enable},
	})
	if err != nil {
		if enable {
			return notice.New(notice.TunEnableFailed)
		}
		return notice.New(notice.TunDisableFailed)
	}
	return c.do(http.MethodPatch, "/configs", body, 0)
}

// Reload 触发 mihomo 重载 config.yaml。
//
// 两处 mihomo 行为需要兼容：
//  1. PUT /configs 会强制解析请求体，空 body 被判为非法，必须发送空 JSON 对象；
//  2. 重载会同步重新解析整份配置，实测耗时超过 2 秒，使用更宽的有界超时。
func (c *Client) Reload() notice.Notice {
	timeout := c.ReloadTimeout
	if timeout <= 0 {
		timeout = reloadTimeout
	}
	return c.do(http.MethodPut, "/configs?force=true", []byte("{}"), timeout)
}
