package integration_test

import (
	"os/exec"
	"testing"
)

func TestMatrix(t *testing.T) {
	runDistribution(t, "matrix")
}

func runDistribution(t *testing.T, name string) {
	t.Helper()
	cmd := exec.Command("node", "--test", "--test-name-pattern=^"+name+"$", "packaging/npm/install.test.js")
	cmd.Dir = "../.."
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	t.Log(string(output))
}
