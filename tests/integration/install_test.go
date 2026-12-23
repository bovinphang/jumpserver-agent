package integration_test

import (
	"testing"
)

func TestInstall(t *testing.T) {
	runDistribution(t, "install")
}
