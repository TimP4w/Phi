package prometheus

import (
	"cmp"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/timp4w/phi/internal/config"
	kube "github.com/timp4w/phi/internal/core/kubernetes"
	"github.com/timp4w/phi/internal/core/metrics"
)

const defaultPort = 9090

// locator resolves the Prometheus base URL: configured override first, otherwise
// well-known Services from the KubeStore cache. Results are cached for 30s
// so a missing Prometheus is re-checked without hammering the store.
type locator struct {
	enabled   bool
	url       string
	store     kube.KubeStore
	mu        sync.Mutex
	cachedURL string
	cachedErr error
	cachedAt  time.Time
}

func newLocator(cfg config.Config, store kube.KubeStore) *locator {
	return &locator{enabled: cfg.PrometheusEnabled, url: cfg.PrometheusURL, store: store}
}

func (l *locator) Resolve() (string, error) {
	if !l.enabled {
		return "", metrics.ErrDisabled
	}
	if l.url != "" {
		return l.url, nil
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	if time.Since(l.cachedAt) < 30*time.Second {
		return l.cachedURL, l.cachedErr
	}
	l.cachedURL, l.cachedErr = l.discover()
	l.cachedAt = time.Now()
	return l.cachedURL, l.cachedErr
}

func (l *locator) discover() (string, error) {
	var candidates []*kube.Resource
	for _, r := range l.store.GetResources() {
		if r.Kind == "Service" && (isWellKnownPrometheus(r) || isLabelledPrometheus(r)) {
			candidates = append(candidates, r)
		}
	}
	// Undiscovered maps to ErrDisabled: the integration simply stays off until
	// a Prometheus service appears in the store or an URL is configured.
	if len(candidates) == 0 {
		return "", fmt.Errorf("no prometheus service discovered in cluster: %w", metrics.ErrDisabled)
	}

	best := slices.MinFunc(candidates, func(a, b *kube.Resource) int {
		if known := isWellKnownPrometheus(a); known != isWellKnownPrometheus(b) {
			if known {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.Namespace, b.Namespace), cmp.Compare(a.Name, b.Name))
	})
	return fmt.Sprintf("http://%s.%s.svc:%d", best.Name, best.Namespace, prometheusPort(best)), nil
}

// isWellKnownPrometheus matches the Service names used by the prometheus-operator,
// kube-prometheus and the Helm chart. Other PromQL-speaking backends (Thanos,
// Mimir, VictoriaMetrics) are reached via PHI_PROMETHEUS_URL.
func isWellKnownPrometheus(r *kube.Resource) bool {
	switch r.Name {
	case "prometheus-operated", "prometheus-k8s", "prometheus-server":
		return true
	}
	return false
}

func isLabelledPrometheus(r *kube.Resource) bool {
	if r.Labels["app.kubernetes.io/name"] != "prometheus" && r.Labels["app"] != "prometheus" {
		return false
	}
	// The legacy chart labels Alertmanager, node-exporter and pushgateway "app: prometheus" too.
	switch cmp.Or(r.Labels["app.kubernetes.io/component"], r.Labels["component"]) {
	case "", "server", "prometheus":
		return true
	}
	return false
}

// prometheusPort prefers the Service's HTTP API port (named web/http-web/http,
// or the well-known 9090), falling back to the first declared port and finally
// to defaultPort so a non-standard listener is still reachable.
func prometheusPort(r *kube.Resource) int32 {
	if r.ServiceMetadata == nil {
		return defaultPort
	}
	for _, p := range r.ServiceMetadata.Ports {
		switch p.Name {
		case "web", "http-web", "http":
			return p.Port
		}
		if p.Port == defaultPort {
			return p.Port
		}
	}
	if len(r.ServiceMetadata.Ports) > 0 {
		return r.ServiceMetadata.Ports[0].Port
	}
	return defaultPort
}
