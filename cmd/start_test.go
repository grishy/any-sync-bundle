package cmd

import (
	"maps"
	"os"
	"regexp"
	"strconv"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

// Docker's systemd unit sets no TimeoutStopSec, so systemd's default 90s bounds
// `systemctl stop docker` and host shutdown. dockerd waits up to the longest
// container stop timeout plus 5s before it forces its own shutdown.
// https://github.com/moby/moby/blob/master/contrib/init/systemd/docker.service
// https://github.com/moby/moby/blob/master/daemon/daemon.go (shutdownTimeout)
const (
	dockerSystemdStopBudget = 90 * time.Second
	dockerShutdownGrace     = 5 * time.Second
)

// Every documented container stop timeout must outlive the process watchdog,
// so the application rather than Docker owns forced shutdown, and must fit
// Docker's stop budget under systemd, so a host shutdown does not kill dockerd
// before the bundle has stopped.
func TestDocumentedStopTimeoutsFitShutdownPolicy(t *testing.T) {
	stopTimeouts := composeStopGracePeriods(t)
	maps.Copy(stopTimeouts, readmeStopTimeouts(t))

	for source, timeout := range stopTimeouts {
		if timeout <= ShutdownTimeout {
			t.Errorf("%s: stop timeout %v must exceed shutdown timeout %v", source, timeout, ShutdownTimeout)
		}
		if timeout+dockerShutdownGrace > dockerSystemdStopBudget {
			t.Errorf(
				"%s: stop timeout %v plus dockerd grace %v exceeds the systemd stop budget %v",
				source, timeout, dockerShutdownGrace, dockerSystemdStopBudget,
			)
		}
	}
}

func composeStopGracePeriods(t *testing.T) map[string]time.Duration {
	t.Helper()

	composePaths := []string{
		"../compose.aio.yml",
		"../compose.external.yml",
		"../compose.s3.yml",
		"../compose.traefik.yml",
	}

	periods := make(map[string]time.Duration, len(composePaths))
	for _, composePath := range composePaths {
		data, err := os.ReadFile(composePath)
		if err != nil {
			t.Fatalf("read %s: %v", composePath, err)
		}

		var compose struct {
			Services map[string]struct {
				StopGracePeriod string `yaml:"stop_grace_period"`
			} `yaml:"services"`
		}
		if unmarshalErr := yaml.Unmarshal(data, &compose); unmarshalErr != nil {
			t.Fatalf("parse %s: %v", composePath, unmarshalErr)
		}

		bundle, ok := compose.Services["any-sync-bundle"]
		if !ok {
			t.Fatalf("%s does not define the any-sync-bundle service", composePath)
		}
		if bundle.StopGracePeriod == "" {
			t.Fatalf("%s does not bound the bundle stop grace period", composePath)
		}

		period, err := time.ParseDuration(bundle.StopGracePeriod)
		if err != nil {
			t.Fatalf("parse stop_grace_period in %s: %v", composePath, err)
		}
		periods[composePath] = period
	}
	return periods
}

func readmeStopTimeouts(t *testing.T) map[string]time.Duration {
	t.Helper()

	data, err := os.ReadFile("../README.md")
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}

	matches := regexp.MustCompile(`--stop-timeout (\d+)`).FindAllSubmatch(data, -1)
	if len(matches) == 0 {
		t.Fatal("README.md does not document a --stop-timeout")
	}

	timeouts := make(map[string]time.Duration, len(matches))
	for i, match := range matches {
		seconds, atoiErr := strconv.Atoi(string(match[1]))
		if atoiErr != nil {
			t.Fatalf("parse README.md --stop-timeout %q: %v", match[1], atoiErr)
		}
		timeouts["README.md --stop-timeout #"+strconv.Itoa(i+1)] = time.Duration(seconds) * time.Second
	}
	return timeouts
}
