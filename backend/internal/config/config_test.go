package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/timp4w/phi/internal/core/logging"
)

func clearEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"PHI_DEV", "PHI_LOG_LEVEL", "PHI_ALLOWED_ORIGIN", "PHI_KUBE_CONFIG_PATH",
		"PHI_KUBE_QPS", "PHI_KUBE_BURST", "PHI_PROMETHEUS_ENABLED", "PHI_PROMETHEUS_URL",
	} {
		t.Setenv(name, "")
	}
}

func TestLoad_Defaults(t *testing.T) {
	clearEnv(t)
	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, Config{
		LogLevel: logging.InfoLevel, KubeQPS: 1000, KubeBurst: 1000, PrometheusEnabled: true,
	}, cfg)
}

func TestLoad_ReadsEveryVariable(t *testing.T) {
	clearEnv(t)
	t.Setenv("PHI_DEV", "true")
	t.Setenv("PHI_LOG_LEVEL", "debug")
	t.Setenv("PHI_ALLOWED_ORIGIN", "http://localhost:5173/")
	t.Setenv("PHI_KUBE_CONFIG_PATH", "/tmp/kubeconfig")
	t.Setenv("PHI_KUBE_QPS", "50")
	t.Setenv("PHI_KUBE_BURST", "75")
	t.Setenv("PHI_PROMETHEUS_ENABLED", "False")
	t.Setenv("PHI_PROMETHEUS_URL", "http://prom:9090/")

	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, Config{
		Dev: true, LogLevel: logging.DebugLevel, AllowedOrigin: "http://localhost:5173",
		KubeConfigPath: "/tmp/kubeconfig", KubeQPS: 50, KubeBurst: 75,
		PrometheusEnabled: false, PrometheusURL: "http://prom:9090",
	}, cfg)
}

func TestLoad_ReportsEveryInvalidValue(t *testing.T) {
	clearEnv(t)
	t.Setenv("PHI_LOG_LEVEL", "verbose")
	t.Setenv("PHI_KUBE_QPS", "50/s")
	t.Setenv("PHI_KUBE_BURST", "1.5")
	t.Setenv("PHI_PROMETHEUS_URL", "user:s3cret@prom:9090")

	_, err := Load()
	for _, name := range []string{"PHI_LOG_LEVEL", "PHI_KUBE_QPS", "PHI_KUBE_BURST", "PHI_PROMETHEUS_URL"} {
		assert.ErrorContains(t, err, name)
	}
	assert.NotContains(t, err.Error(), "s3cret")
}

func TestLoad_RejectsNonPositiveLimits(t *testing.T) {
	for _, value := range []string{"0", "-1"} {
		clearEnv(t)
		t.Setenv("PHI_KUBE_QPS", value)
		t.Setenv("PHI_KUBE_BURST", value)
		_, err := Load()
		assert.ErrorContains(t, err, "PHI_KUBE_QPS")
		assert.ErrorContains(t, err, "PHI_KUBE_BURST")
	}
}

func TestLoad_AllowedOrigin(t *testing.T) {
	for _, value := range []string{"*", "http://localhost:5173", "https://phi.example"} {
		clearEnv(t)
		t.Setenv("PHI_ALLOWED_ORIGIN", value)
		cfg, err := Load()
		assert.NoError(t, err)
		assert.Equal(t, value, cfg.AllowedOrigin)
	}
	for _, value := range []string{"localhost:5173", "http://phi.example/app", "http://phi.example?x=1", "ftp://phi.example"} {
		clearEnv(t)
		t.Setenv("PHI_ALLOWED_ORIGIN", value)
		_, err := Load()
		assert.ErrorContains(t, err, "PHI_ALLOWED_ORIGIN", value)
	}
}
