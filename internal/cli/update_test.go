package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
)

func TestUpdateEnvelope(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	for _, tc := range []struct {
		args []string
		ok   bool
	}{
		{[]string{"--check", "--skills-layout", "suite"}, false},
		{[]string{"--skills-layout", "invalid"}, false},
		{[]string{"--sync-only"}, true},
	} {
		var out, stderr bytes.Buffer
		code := Run(context.Background(), append([]string{"update", "--json"}, tc.args...), "1.2.3", &out, &stderr)
		var result struct {
			OK bool `json:"ok"`
		}
		if !json.Valid(out.Bytes()) || json.Unmarshal(out.Bytes(), &result) != nil || result.OK != tc.ok || (code == 0) != tc.ok {
			t.Fatal(tc.args, code, out.String(), stderr.String())
		}
	}
}
