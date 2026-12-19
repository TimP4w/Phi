package prometheus

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/timp4w/phi/internal/config"
	"github.com/timp4w/phi/internal/core/kubernetes"
	"github.com/timp4w/phi/internal/core/metrics"
	mocks "github.com/timp4w/phi/internal/testing/testdata"
)

func emptyStore(t *testing.T) *mocks.KubeStore {
	s := mocks.NewKubeStore(t)
	s.On("GetResources").Return(map[string]*kubernetes.Resource{}).Maybe()
	return s
}

func TestLocatorConfiguredURL(t *testing.T) {
	cfg := withURL("http://prom.example:9090")
	l := newLocator(cfg, emptyStore(t))
	url, err := l.Resolve()
	assert.NoError(t, err)
	assert.Equal(t, "http://prom.example:9090", url)
}

func TestLocatorDisabled(t *testing.T) {
	cfg := config.Config{PrometheusURL: "http://ignored:9090"}
	l := newLocator(cfg, emptyStore(t))
	_, err := l.Resolve()
	assert.ErrorIs(t, err, metrics.ErrDisabled)
}

func TestLocatorDiscoversServiceByLabel(t *testing.T) {
	cfg := withURL("")
	s := mocks.NewKubeStore(t)
	s.On("GetResources").Return(map[string]*kubernetes.Resource{
		"svc1": {UID: "svc1", Kind: "Service", Name: "kps-prometheus", Namespace: "monitoring",
			Labels: map[string]string{"app.kubernetes.io/name": "prometheus"}},
	})
	l := newLocator(cfg, s)
	url, err := l.Resolve()
	assert.NoError(t, err)
	assert.Equal(t, "http://kps-prometheus.monitoring.svc:9090", url)
}

func TestLocatorNotFoundIsDisabled(t *testing.T) {
	cfg := withURL("")
	l := newLocator(cfg, emptyStore(t))
	_, err := l.Resolve()
	assert.ErrorIs(t, err, metrics.ErrDisabled)
}

func withURL(url string) config.Config {
	return config.Config{PrometheusEnabled: true, PrometheusURL: url}
}

func promServer(t *testing.T, handler http.HandlerFunc) config.Config {
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return withURL(srv.URL)
}

func TestQueryParsesVector(t *testing.T) {
	cfg := promServer(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v1/query", r.URL.Path)
		r.ParseForm()
		assert.Equal(t, "up", r.Form.Get("query"))
		w.Write([]byte(`{"status":"success","data":{"resultType":"vector","result":[
			{"metric":{"instance":"node1"},"value":[1718200000.123,"1.5"]}]}}`))
	})
	c := NewClient(cfg, emptyStore(t))
	res, err := c.Query(context.Background(), "up", time.Now())
	assert.NoError(t, err)
	assert.Len(t, res, 1)
	assert.Equal(t, "node1", res[0].Labels["instance"])
	assert.Equal(t, int64(1718200000), res[0].Samples[0].Timestamp)
	assert.Equal(t, 1.5, res[0].Samples[0].Value)
}

func TestQueryRangeParsesMatrix(t *testing.T) {
	cfg := promServer(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/v1/query_range", r.URL.Path)
		w.Write([]byte(`{"status":"success","data":{"resultType":"matrix","result":[
			{"metric":{},"values":[[1718200000,"1"],[1718200030,"2"]]}]}}`))
	})
	c := NewClient(cfg, emptyStore(t))
	res, err := c.QueryRange(context.Background(), "q", time.Now().Add(-time.Hour), time.Now(), 30*time.Second)
	assert.NoError(t, err)
	assert.Len(t, res, 1)
	assert.Len(t, res[0].Samples, 2)
	assert.Equal(t, 2.0, res[0].Samples[1].Value)
}

func TestQueryServerErrorIsUnavailable(t *testing.T) {
	cfg := promServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	})
	c := NewClient(cfg, emptyStore(t))
	_, err := c.Query(context.Background(), "up", time.Now())
	assert.ErrorIs(t, err, metrics.ErrUnavailable)
}

func TestStatusActive(t *testing.T) {
	cfg := promServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/-/ready" {
			w.WriteHeader(http.StatusOK)
			return
		}
	})
	c := NewClient(cfg, emptyStore(t))
	st := c.Status()
	assert.Equal(t, metrics.IntegrationActive, st.Status)
	assert.Equal(t, "prometheus", st.Name)
}

func TestStatusDisabledWhenNotConfigured(t *testing.T) {
	cfg := withURL("")
	c := NewClient(cfg, emptyStore(t))
	assert.Equal(t, metrics.IntegrationDisabled, c.Status().Status)
}

func TestStatusUnavailableWhenUnreachable(t *testing.T) {
	cfg := withURL("http://127.0.0.1:1") // nothing listens here
	c := NewClient(cfg, emptyStore(t))
	assert.Equal(t, metrics.IntegrationUnavailable, c.Status().Status)
}

func TestQueryErrorEnvelope(t *testing.T) {
	cfg := promServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"status":"error","errorType":"bad_data","error":"parse error at char 3"}`))
	})
	c := NewClient(cfg, emptyStore(t))
	_, err := c.Query(context.Background(), "sum(", time.Now())
	assert.ErrorContains(t, err, "parse error at char 3")
}

func TestLocatorPrefersWellKnownThenSortsAndSkipsOtherComponents(t *testing.T) {
	svc := func(ns, name string, labels map[string]string) *kubernetes.Resource {
		return &kubernetes.Resource{Kind: "Service", Namespace: ns, Name: name, Labels: labels}
	}
	server := map[string]string{"app": "prometheus", "component": "server"}
	services := map[string]*kubernetes.Resource{
		"1": svc("a", "prom-alertmanager", map[string]string{"app": "prometheus", "component": "alertmanager"}),
		"2": svc("c", "prom", server),
		"3": svc("b", "prom", server),
	}
	resolve := func() string {
		s := mocks.NewKubeStore(t)
		s.On("GetResources").Return(services)
		url, err := newLocator(withURL(""), s).Resolve()
		assert.NoError(t, err)
		return url
	}

	for range 20 {
		assert.Equal(t, "http://prom.b.svc:9090", resolve())
	}
	services["4"] = svc("z", "prometheus-operated", nil)
	assert.Equal(t, "http://prometheus-operated.z.svc:9090", resolve())
}
