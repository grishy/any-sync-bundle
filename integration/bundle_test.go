//go:build integration

package integration

import (
	"context"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestBundleWaitReady_ProcessDiesBeforeReady(t *testing.T) {
	cmd := exec.Command("sh", "-c", "echo 'bundle crashed early'; exit 1")

	bp := startProcess(t, cmd)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	err := bp.waitReady(ctx)
	require.ErrorContains(t, err, "exited before ready")
	require.ErrorContains(t, err, "bundle crashed early")
}
