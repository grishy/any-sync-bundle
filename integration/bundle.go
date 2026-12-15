//go:build integration

package integration

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	bundlecmd "github.com/grishy/any-sync-bundle/cmd"
	"github.com/grishy/any-sync-bundle/config"
)

const (
	bundleReadyEvent            = "bundle_ready"
	bundleShutdownCompleteEvent = "bundle_shutdown_complete"
	filenodeStorageBackendS3    = "filenode_storage_backend_s3"
	shutdownWaitTimeout         = bundlecmd.ShutdownTimeout + 5*time.Second
)

func startBundle(ctx context.Context, t *testing.T, s3 *config.S3Config) *bundleProcess {
	t.Helper()
	dir := t.TempDir()
	binary := filepath.Join(dir, "test-bundle")
	build := exec.CommandContext(ctx, "go", "build", "-o", binary, "..")
	output, err := build.CombinedOutput()
	require.NoError(t, err, "build bundle:\n%s", output)

	mongoURI := startMongo(ctx, t)
	redisURI := startRedis(ctx, t)
	args := []string{
		"start-bundle",
		"--bundle-config", filepath.Join(dir, "bundle.yml"),
		"--client-config", filepath.Join(dir, "client.yml"),
		"--initial-storage", filepath.Join(dir, "storage"),
		"--initial-mongo-uri", mongoURI,
		"--initial-redis-uri", redisURI,
		"--initial-external-addrs", "127.0.0.1",
	}
	if s3 != nil {
		args = append(args,
			"--initial-s3-bucket", s3.Bucket,
			"--initial-s3-endpoint", s3.Endpoint,
			"--initial-s3-region", s3.Region,
			"--initial-s3-force-path-style",
		)
	}

	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir = dir
	return startProcess(t, cmd)
}

type bundleProcess struct {
	cmd     *exec.Cmd
	done    chan struct{}
	waitErr error // Read only after done closes.
	mu      sync.Mutex
	output  strings.Builder
}

func startProcess(t *testing.T, cmd *exec.Cmd) *bundleProcess {
	t.Helper()
	bp := &bundleProcess{cmd: cmd, done: make(chan struct{})}
	// Let os/exec drain both streams before Wait returns.
	cmd.Stdout, cmd.Stderr = bp, bp
	require.NoError(t, cmd.Start())
	go func() {
		bp.waitErr = cmd.Wait()
		close(bp.done)
	}()
	return bp
}

func (bp *bundleProcess) Write(p []byte) (int, error) {
	bp.mu.Lock()
	defer bp.mu.Unlock()
	return bp.output.Write(p)
}

func (bp *bundleProcess) logs() string {
	bp.mu.Lock()
	defer bp.mu.Unlock()
	return bp.output.String()
}

func (bp *bundleProcess) waitReady(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()

	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for !strings.Contains(bp.logs(), bundleReadyEvent) {
		select {
		case <-bp.done:
			return fmt.Errorf("bundle exited before ready (%s)\n%s", bp.cmd.ProcessState, bp.logs())
		case <-ctx.Done():
			return fmt.Errorf("waiting for bundle readiness: %w\n%s", ctx.Err(), bp.logs())
		case <-ticker.C:
		}
	}

	dialer := net.Dialer{Timeout: time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", "127.0.0.1:33010")
	if err != nil {
		return err
	}
	return conn.Close()
}

func (bp *bundleProcess) stop() error {
	if err := bp.cmd.Process.Signal(os.Interrupt); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}

	select {
	case <-bp.done:
		if bp.waitErr != nil {
			return fmt.Errorf("bundle exited during shutdown: %w\n%s", bp.waitErr, bp.logs())
		}
		if !strings.Contains(bp.logs(), bundleShutdownCompleteEvent) {
			return fmt.Errorf("bundle exited without shutdown marker %q\n%s", bundleShutdownCompleteEvent, bp.logs())
		}
		return nil
	case <-time.After(shutdownWaitTimeout):
		_ = bp.cmd.Process.Kill()
		<-bp.done
		return errors.New("timeout during shutdown, killed process")
	}
}
