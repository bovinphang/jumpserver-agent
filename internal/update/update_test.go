package update

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type fixture func(*http.Request) (*http.Response, error)

func (f fixture) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestReadOnly(t *testing.T) {
	old := client
	defer func() { client = old }()
	tag := "v1.2.3"
	client = &http.Client{Transport: fixture(func(req *http.Request) (*http.Response, error) {
		if !strings.HasSuffix(req.URL.Path, "/releases/latest") {
			t.Fatal(req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"tag_name":"` + tag + `"}`))}, nil
	})}
	for _, cur := range []string{"1.2.2", "1.2.3", "1.3.0", "1.2.3-rc.1"} {
		r := Report{Current: cur}
		path, e := Run(context.Background(), &r, true, true)
		if e != nil || path != "" || r.Updated || r.Available != (cur == "1.2.2" || cur == "1.2.3-rc.1") {
			t.Fatal(cur, r, e)
		}
	}
	tag = "v1.2.3/invalid"
	if _, e := Run(context.Background(), &Report{Current: "1.0.0"}, true, false); e == nil {
		t.Fatal("invalid tag")
	}
}
