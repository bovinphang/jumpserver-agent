package integration_test

import (
	"testing"
)

func TestRelease(t *testing.T) {
	runDistribution(t, "release")
}
