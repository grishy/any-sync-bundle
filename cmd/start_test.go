package cmd

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestComposeStopGracePeriod(t *testing.T) {
	// Leave dockerd its 5s shutdown grace within systemd's default 90s stop budget.
	const maxGracePeriod = 90*time.Second - 5*time.Second

	for _, path := range []string{
		"../compose.aio.yml",
		"../compose.external.yml",
		"../compose.s3.yml",
		"../compose.traefik.yml",
	} {
		t.Run(path, func(t *testing.T) {
			data, err := os.ReadFile(path)
			require.NoError(t, err)

			var compose struct {
				Services struct {
					Bundle struct {
						StopGracePeriod time.Duration `yaml:"stop_grace_period"`
					} `yaml:"any-sync-bundle"`
				} `yaml:"services"`
			}
			require.NoError(t, yaml.Unmarshal(data, &compose))

			grace := compose.Services.Bundle.StopGracePeriod
			assert.Greater(t, grace, ShutdownTimeout)
			assert.LessOrEqual(t, grace, maxGracePeriod)
		})
	}
}
