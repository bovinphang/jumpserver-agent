package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvelope(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.yaml")
	for _, tc := range []struct {
		args string
		exit int
	}{{"version", 0}, {"schema", 0}, {"--bad-flag", 2}, {"inspect service a --service ../foo", 2}, {"exec a --command id --script-text id", 2}, {"policy set a full", 4}, {"assets list", 0}, {"skills list", 0}} {
		var out, err bytes.Buffer
		args := append([]string{"--non-interactive", "--json", "--config", p}, strings.Fields(tc.args)...)
		got := Run(context.Background(), args, "test", &out, &err)
		if got != tc.exit || !json.Valid(out.Bytes()) || strings.Count(out.String(), "\n") != 1 {
			t.Errorf("%s: %d %s %s", tc.args, got, out.String(), err.String())
		}
	}
}
