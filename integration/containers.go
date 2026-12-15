//go:build integration

package integration

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/mongodb"
	"github.com/testcontainers/testcontainers-go/modules/redis"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/grishy/any-sync-bundle/config"
)

const (
	mongoImage = "mongo:8.0.40"
	redisImage = "redis/redis-stack-server:7.4.0-v8"
	// Silo ships both the MinIO server and the mc client.
	minioImage = "docker.io/pgsty/silo:RELEASE.2026-12-07T07-00-00Z@sha256:03a0c8c46c8d171499b7a7765aaea4e868b1efa6c2706b792f863ceffcf3a293"
)

func startMongo(ctx context.Context, t *testing.T) string {
	t.Helper()
	container, err := mongodb.Run(ctx, mongoImage, mongodb.WithReplicaSet("rs0"))
	testcontainers.CleanupContainer(t, container)
	require.NoError(t, err)

	uri, err := container.ConnectionString(ctx)
	require.NoError(t, err)
	return uri + "&directConnection=true"
}

func startRedis(ctx context.Context, t *testing.T) string {
	t.Helper()
	container, err := redis.Run(ctx, redisImage)
	testcontainers.CleanupContainer(t, container)
	require.NoError(t, err)

	uri, err := container.ConnectionString(ctx)
	require.NoError(t, err)
	return uri
}

func startMinIO(ctx context.Context, t *testing.T) *config.S3Config {
	t.Helper()
	const (
		accessKey = "integration-key"
		secretKey = "integration-secret"
		bucket    = "anytype-data"
		region    = "custom-test-region"
	)

	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		Image:        minioImage,
		ExposedPorts: []string{"9000/tcp"},
		Env: map[string]string{
			"MINIO_ROOT_USER":     accessKey,
			"MINIO_ROOT_PASSWORD": secretKey,
			"MINIO_REGION":        region,
			"MC_HOST_local":       "http://" + accessKey + ":" + secretKey + "@127.0.0.1:9000",
		},
		Cmd:        []string{"server", "/data"},
		WaitingFor: wait.ForHTTP("/minio/health/live").WithPort("9000/tcp"),
		Started:    true,
	})
	testcontainers.CleanupContainer(t, container)
	require.NoError(t, err)
	testcontainers.RequireContainerExec(ctx, t, container, []string{"mc", "mb", "local/" + bucket})

	endpoint, err := container.PortEndpoint(ctx, "9000/tcp", "http")
	require.NoError(t, err)
	t.Setenv("AWS_ACCESS_KEY_ID", accessKey)
	t.Setenv("AWS_SECRET_ACCESS_KEY", secretKey)
	return &config.S3Config{
		Bucket:         bucket,
		Endpoint:       endpoint,
		Region:         region,
		ForcePathStyle: true,
	}
}
