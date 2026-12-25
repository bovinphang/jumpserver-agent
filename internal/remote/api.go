package remote

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/zalando/go-keyring"
)

var safeID = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
var apiFailure = &failure{"API_RESPONSE_ERROR", "JumpServer API 响应异常，请检查服务地址及版本"}

func (c *Client) scope() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join([]string{c.cfg.URL, c.cfg.Username, c.cfg.OrgID, c.cfg.Auth}, "\x00"))))
}
func (c *Client) credentials() credential {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.auth.Secret != "" {
		return c.auth
	}
	raw, err := keyring.Get("jsa", c.scope())
	if err != nil {
		return credential{}
	}
	var auth credential
	if json.Unmarshal([]byte(raw), &auth) != nil {
		return credential{}
	}
	return auth
}
func (c *Client) LoggedIn() bool { return c.credentials().Secret != "" }
func (c *Client) Logout() error {
	c.Close()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.auth = credential{}
	err := keyring.Delete("jsa", c.scope())
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return errors.New("无法确认系统凭据已清除")
	}
	return nil
}
func (c *Client) Login(ctx context.Context, keyID, secret string) error {
	if secret == "" || c.cfg.Username == "" {
		return invalid
	}
	auth := credential{Secret: secret}
	switch c.cfg.Auth {
	case "access_key":
		if !safeID.MatchString(keyID) {
			return invalid
		}
		auth.ID = keyID
	case "password":
		hc := *c.http
		hc.Jar, _ = cookiejar.New(nil)
		data := map[string]string{"username": c.cfg.Username, "password": secret}
		var reply struct{ Token string }
		login := func() error { return c.request(ctx, &hc, credential{}, "authentication/auth/", data, &reply) }
		err := login()
		if errors.Is(err, mfa) {
			code, e := prompt(ctx, "mfa")
			if e != nil {
				return e
			}
			if e = c.request(ctx, &hc, credential{}, "authentication/mfa/verify/", map[string]string{"type": "otp", "code": code}, nil); e != nil {
				return e
			}
			err = login()
		}
		if err != nil {
			return err
		}
		if reply.Token == "" {
			return expired
		}
		auth.Secret = reply.Token
	case "token":
	default:
		return invalid
	}
	var profile struct{ Username string }
	if err := c.request(ctx, c.http, auth, "users/profile/", nil, &profile); err != nil {
		return err
	}
	if profile.Username != c.cfg.Username {
		return denied
	}
	raw, _ := json.Marshal(auth)
	c.Close()
	c.mu.Lock()
	defer c.mu.Unlock()
	if keyring.Set("jsa", c.scope(), string(raw)) != nil {
		c.auth = auth
	} else {
		c.auth = credential{}
	}
	return nil
}

func (a credential) sign(req *http.Request) {
	if a.ID == "" {
		if a.Secret != "" {
			req.Header.Set("Authorization", "Bearer "+a.Secret)
		}
		return
	}
	date := time.Now().UTC().Format(http.TimeFormat)
	req.Header.Set("Date", date)
	mac := hmac.New(sha256.New, []byte(a.Secret))
	fmt.Fprintf(mac, "(request-target): %s %s\naccept: application/json\ndate: %s", strings.ToLower(req.Method), req.URL.RequestURI(), date)
	req.Header.Set("Authorization", fmt.Sprintf(`Signature keyId="%s",algorithm="hmac-sha256",headers="(request-target) accept date",signature="%s"`, a.ID, base64.StdEncoding.EncodeToString(mac.Sum(nil))))
}
func (c *Client) call(ctx context.Context, path string, body any, result any) error {
	auth := c.credentials()
	if auth.Secret == "" {
		return expired
	}
	return c.request(ctx, c.http, auth, path, body, result)
}
func (c *Client) request(ctx context.Context, hc *http.Client, auth credential, path string, body any, result any) error {
	base, err := url.Parse(c.cfg.URL)
	if err != nil || base.Scheme != "https" || base.Hostname() == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		return invalid
	}
	method := "GET"
	var buf bytes.Buffer
	if body != nil {
		method = "POST"
		if json.NewEncoder(&buf).Encode(body) != nil {
			return invalid
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.cfg.URL, "/")+"/api/v1/"+path, &buf)
	if err != nil {
		return invalid
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.cfg.OrgID != "" {
		req.Header.Set("X-JMS-ORG", c.cfg.OrgID)
	}
	auth.sign(req)
	res, err := hc.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return context.DeadlineExceeded
		}
		return connectionError(err)
	}
	defer res.Body.Close()
	const limit = 8 << 20
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(raw) > limit {
		return apiFailure
	}
	var flags struct{ Error, Code string }
	_ = json.Unmarshal(raw, &flags)
	for _, code := range []string{flags.Error, flags.Code} {
		switch strings.ToLower(code) {
		case "mfa_required", "mfa_code_required":
			return mfa
		case "acl_review", "login_confirm_wait":
			return approval
		case "login_confirm_error", "acl_error":
			return denied
		}
	}
	switch res.StatusCode {
	case http.StatusTooManyRequests:
		return &failure{"API_RATE_LIMITED", "JumpServer API 请求频率超限（HTTP 429），请稍后重试"}
	case 401:
		return expired
	case 403:
		return denied
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 || flags.Error != "" {
		if auth.Secret == "" {
			return expired
		}
		return &failure{"API_RESPONSE_ERROR", fmt.Sprintf("JumpServer API 返回 HTTP %d，请核对服务版本和请求参数", res.StatusCode)}
	}
	if result != nil && json.Unmarshal(raw, result) != nil {
		return &failure{"API_RESPONSE_ERROR", "JumpServer API 响应格式不兼容"}
	}
	return nil
}
