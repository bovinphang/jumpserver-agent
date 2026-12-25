package remote

import (
	"net/http"
	"net/http/httptest"

	"strings"
	"testing"
	"time"
)

func TestCertificatePin(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "HEAD" && r.Header.Get("Authorization") != "" {
			t.Error("probe sent credentials")
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	cfg := Config{URL: srv.URL}
	check := func() (string, error) { return CheckCertificate(t.Context(), cfg, 5*time.Second) }
	pin, err := check()
	if err != nil || pin != fingerprint(srv.Certificate()) {
		t.Fatalf("probe: %v", err)
	}
	cfg.TLSSHA256 = pin
	if p, err := check(); err != nil || p != "" {
		t.Fatalf("trusted: %v", err)
	}
	request := func() error {
		c := New(cfg, "", 0)
		defer c.http.CloseIdleConnections()
		return c.request(t.Context(), c.http, credential{Secret: "dummy"}, "users/profile/", nil, nil)
	}
	if err := request(); err != expired {
		t.Fatalf("401: %v", err)
	}
	cfg.TLSSHA256 = strings.Repeat("0", 64)
	if p, err := check(); err != pinFailure || p != "" {
		t.Fatalf("changed: %v", err)
	}
	if err := request(); err != pinFailure {
		t.Fatalf("API: %v", err)
	}
}
