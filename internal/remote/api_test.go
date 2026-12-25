package remote

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/zalando/go-keyring"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLoginAssetsAndTicket(t *testing.T) {
	keyring.MockInit()
	for _, mode := range []string{"password", "access_key", "token"} {
		t.Run(mode, func(t *testing.T) {
			var verified bool
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/v1/authentication/auth/":
					if !verified {
						http.SetCookie(w, &http.Cookie{Name: "sessionid", Value: "test", Path: "/"})
						w.WriteHeader(400)
						fmt.Fprint(w, `{"error":"mfa_required"}`)
						return
					}
					fmt.Fprint(w, `{"token":"example"}`)
					return
				case "/api/v1/authentication/mfa/verify/":
					if _, err := r.Cookie("sessionid"); err != nil {
						t.Error(err)
					}
					verified = true
					fmt.Fprint(w, `{"msg":"ok"}`)
					return
				}
				auth := r.Header.Get("Authorization")
				if mode == "access_key" && !strings.HasPrefix(auth, "Signature ") || mode != "access_key" && auth != "Bearer example" {
					t.Error("认证方式不匹配")
				}
				switch r.URL.Path {
				case "/api/v1/users/profile/":
					fmt.Fprint(w, `{"username":"test"}`)
				case "/api/v1/perms/users/self/assets/":
					offset := r.URL.Query().Get("offset")
					fmt.Fprintf(w, `{"count":2,"results":[{"id":"node%s","name":"linux","address":"10.0.0.1","permed_accounts":[{"name":"admin","username":"root","alias":"account-alias"}]}]}`, offset)
				case "/api/v1/perms/users/self/assets/node0/":
					fmt.Fprint(w, `{"id":"node0","address":"10.0.0.1","permed_accounts":[{"name":"admin","username":"root","alias":"account-alias"}]}`)
				case "/api/v1/authentication/connection-token/":
					var body map[string]string
					if json.NewDecoder(r.Body).Decode(&body) != nil || body["account"] != "account-alias" || body["asset"] != "node0" {
						t.Error("连接账号或资产不匹配")
					}
					fmt.Fprint(w, `{"id":"abc","value":"temporary","is_active":false,"from_ticket":"ticket","from_ticket_info":{"check_ticket_api":{"method":"GET","url":"/api/v1/tickets/tickets/ticket/"}}}`)
				case "/api/v1/tickets/tickets/ticket/":
					fmt.Fprint(w, `{"state":{"value":"approved"}}`)
				default:
					t.Error(r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			cfg := Config{URL: server.URL, Username: "test", Auth: mode}
			c := New(cfg, "", time.Minute)
			c.http.Transport = server.Client().Transport
			ctx := WithPrompt(context.Background(), func(string) (string, error) { return "test", nil })
			if err := c.Login(ctx, "key", "example"); err != nil {
				t.Fatal(err)
			}
			if !New(cfg, "", 0).LoggedIn() {
				t.Fatal("凭据未保存")
			}
			list, err := c.Assets(ctx)
			if err != nil || len(list) != 2 || list[0].ID == list[1].ID || list[0].Account != "root" {
				t.Fatal(list, err)
			}
			user, pw, err := c.token(ctx, list[0])
			if err != nil || user != "JMS-abc" || pw != "temporary" {
				t.Fatal(err)
			}
			if ok, e := c.Authorized(ctx, list[0]); !ok || e != nil {
				t.Fatal("授权核验失败", e)
			}
			changed := list[0]
			changed.Account = "someone-else"
			if ok, e := c.Authorized(ctx, changed); ok || e != nil {
				t.Fatal("账号不匹配", e)
			}
			legacy := list[0]
			legacy.Route = "admin"
			if _, _, err := c.token(ctx, legacy); err != nil {
				t.Fatal(err)
			}
			if err := c.Logout(); err != nil || c.LoggedIn() {
				t.Fatal(err)
			}
		})
	}
}
func TestApprovalNeverAssumesSuccess(t *testing.T) {
	c := New(Config{}, "", 0)
	if err := c.wait(context.Background(), ticket{}); Code(err) != "APPROVAL_PENDING" {
		t.Fatal(err)
	}
}

func TestRejectAndIsolate(t *testing.T) {
	keyring.MockInit()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/users/profile/":
			fmt.Fprint(w, `{"username":"test"}`)
		case "/api/v1/tickets/tickets/id/":
			fmt.Fprint(w, `{"state":"rejected"}`)
		case "/api/v1/redirect/":
			http.Redirect(w, r, "/api/v1/leak/", http.StatusTemporaryRedirect)
		default:
			t.Error("未知地址")
		}
	}))
	defer server.Close()
	cfg := Config{URL: server.URL, Username: "test", Auth: "token"}
	c := New(cfg, "", 0)
	c.http.Transport = server.Client().Transport
	ctx := WithPrompt(context.Background(), func(string) (string, error) { return "", nil })
	if err := c.Login(ctx, "", "example"); err != nil {
		t.Fatal(err)
	}
	cfg.Username = "other"
	if New(cfg, "", 0).LoggedIn() {
		t.Fatal("跨账号共享凭据")
	}
	var info ticket
	info.Check.Method = "GET"
	info.Check.URL = "/api/v1/tickets/tickets/id/"
	if err := c.wait(ctx, info); Code(err) != "POLICY_DENIED" {
		t.Fatal(err)
	}
	info.Check.URL = "https://example.invalid/api/v1/tickets/tickets/id/"
	if err := c.wait(ctx, info); Code(err) != "APPROVAL_PENDING" {
		t.Fatal(err)
	}
	if err := c.call(ctx, "redirect/", nil, nil); err == nil {
		t.Fatal("跟随重定向")
	}
}

func TestRateLimited(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusTooManyRequests) }))
	defer srv.Close()
	c := New(Config{URL: srv.URL}, "", 0)
	c.http.Transport = srv.Client().Transport
	c.auth = credential{Secret: "fixture"}
	if _, e := c.Authorized(t.Context(), Asset{ID: "a:b"}); Code(e) != "API_RATE_LIMITED" {
		t.Fatal(e)
	}
}
