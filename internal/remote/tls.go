package remote

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

var (
	certFailure    = &failure{"TLS_CERTIFICATE_ERROR", "HTTPS 证书验证失败，请核对服务地址、证书有效期和签发机构"}
	pinFailure     = &failure{"TLS_PIN_MISMATCH", "HTTPS 证书指纹已变化，已阻止连接。请向管理员核实后再更新配置中的 tls_sha256"}
	networkFailure = &failure{"API_CONNECTION_ERROR", "无法连接 JumpServer API，请检查网络、代理和 HTTPS 地址"}
)

func fingerprint(cert *x509.Certificate) string {
	return fmt.Sprintf("%X", sha256.Sum256(cert.Raw))
}

// The exact leaf replaces CA trust only for this client's configured API.
// Verify the pin on every handshake, including resumed sessions.
func apiTransport(pin string) http.RoundTripper {
	if pin == "" {
		return nil
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{
		InsecureSkipVerify: true, // Replaced by mandatory leaf pin and server certificate checks below.
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 || fingerprint(cs.PeerCertificates[0]) != pin {
				return pinFailure
			}
			return validateLeaf(cs.PeerCertificates[0])
		},
	}
	return tr
}

func validateLeaf(cert *x509.Certificate) error {
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	if _, err := cert.Verify(x509.VerifyOptions{Roots: roots}); err != nil {
		return certFailure
	}
	return nil
}

func connectionError(err error) error {
	var verification *tls.CertificateVerificationError
	switch {
	case errors.Is(err, pinFailure):
		return pinFailure
	case errors.Is(err, certFailure), errors.As(err, &verification):
		return certFailure
	case errors.Is(err, context.DeadlineExceeded):
		return &failure{"TASK_TIMEOUT", "连接 JumpServer API 超时"}
	}
	return networkFailure
}

// CheckCertificate probes without credentials or redirects. Only an untrusted
// issuer or name mismatch can be resolved by independently verifying a pin.
func CheckCertificate(ctx context.Context, c Config, timeout time.Duration) (string, error) {
	u, err := url.Parse(c.URL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", invalid
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, c.URL, nil)
	if err != nil {
		return "", invalid
	}
	req.Close = true
	client := New(c, "", 0).http
	client.Timeout = timeout
	res, err := client.Do(req)
	if err == nil {
		res.Body.Close()
		return "", nil
	}
	var verification *tls.CertificateVerificationError
	var unknown x509.UnknownAuthorityError
	var mismatch x509.HostnameError
	if c.TLSSHA256 == "" && errors.As(err, &verification) && len(verification.UnverifiedCertificates) > 0 && (errors.As(err, &unknown) || errors.As(err, &mismatch)) {
		leaf := verification.UnverifiedCertificates[0]
		if validateLeaf(leaf) == nil {
			return fingerprint(leaf), nil
		}
	}
	return "", connectionError(err)
}
