// Package config reads and validates every PHI_* environment variable once, at startup.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/timp4w/phi/internal/core/logging"
)

const defaultKubeRateLimit = 1000

type Config struct {
	Dev               bool
	LogLevel          logging.LogLevel
	AllowedOrigin     string // extra browser origin for REST and WebSocket; empty means same-origin
	KubeConfigPath    string // only used in dev mode
	KubeQPS           int
	KubeBurst         int
	PrometheusEnabled bool
	PrometheusURL     string // empty means auto-discovery
}

func Load() (Config, error) {
	logLevel, logLevelErr := parseLogLevel("PHI_LOG_LEVEL")
	qps, qpsErr := parsePositiveInt("PHI_KUBE_QPS", defaultKubeRateLimit)
	burst, burstErr := parsePositiveInt("PHI_KUBE_BURST", defaultKubeRateLimit)
	allowedOrigin, originErr := parseOrigin("PHI_ALLOWED_ORIGIN")
	prometheusURL, prometheusErr := parseHTTPURL("PHI_PROMETHEUS_URL")

	return Config{
		Dev:            os.Getenv("PHI_DEV") == "true",
		LogLevel:       logLevel,
		AllowedOrigin:  allowedOrigin,
		KubeConfigPath: os.Getenv("PHI_KUBE_CONFIG_PATH"),
		KubeQPS:        qps,
		KubeBurst:      burst,
		// Only the literal "false" (any case) disables; all other values mean enabled.
		PrometheusEnabled: !strings.EqualFold(os.Getenv("PHI_PROMETHEUS_ENABLED"), "false"),
		PrometheusURL:     prometheusURL,
	}, errors.Join(logLevelErr, originErr, qpsErr, burstErr, prometheusErr)
}

func parseLogLevel(name string) (logging.LogLevel, error) {
	level := logging.LogLevel(os.Getenv(name))
	if level == "" {
		return logging.InfoLevel, nil
	}
	valid := []logging.LogLevel{logging.DebugLevel, logging.InfoLevel, logging.WarnLevel, logging.ErrorLevel, logging.FatalLevel}
	if !slices.Contains(valid, level) {
		return "", fmt.Errorf("%s: %q is not one of %v", name, level, valid)
	}
	return level, nil
}

func parsePositiveInt(name string, fallback int) (int, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("%s: %q is not a positive whole number", name, raw)
	}
	return value, nil
}

// parseOrigin accepts "*" or scheme://host[:port], the exact form browsers send.
func parseOrigin(name string) (string, error) {
	if os.Getenv(name) == "*" {
		return "*", nil
	}
	origin, err := parseHTTPURL(name)
	if err != nil {
		return "", err
	}
	if _, hostAndPath, _ := strings.Cut(origin, "://"); strings.ContainsAny(hostAndPath, "/?#@") {
		return "", fmt.Errorf("%s: must be \"*\" or an origin such as http://localhost:5173", name)
	}
	return origin, nil
}

func parseHTTPURL(name string) (string, error) {
	raw := strings.TrimRight(os.Getenv(name), "/")
	if raw == "" {
		return "", nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		// The value may embed credentials, so it is left out of the message.
		return "", fmt.Errorf("%s: not a valid http(s) URL", name)
	}
	return raw, nil
}
