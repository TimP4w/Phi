package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	mcpapi "github.com/timp4w/phi/internal/api/mcp"
	"github.com/timp4w/phi/internal/core/kubernetes"
	kubernetesusecases "github.com/timp4w/phi/internal/core/kubernetes/usecases"
	metricsusecases "github.com/timp4w/phi/internal/core/metrics/usecases"
	realtimeusecases "github.com/timp4w/phi/internal/core/realtime/usecases"
	mocks "github.com/timp4w/phi/internal/testing/testdata"
)

func newTestRouter(t *testing.T) (http.Handler, *mocks.UseCase[kubernetesusecases.GetEventsInput, []kubernetes.Event]) {
	t.Helper()
	uc := UseCases{
		WatchLogs:         mocks.NewUseCase[kubernetesusecases.WatchLogsUseCaseInput, struct{}](t),
		GetResourceYAML:   mocks.NewUseCase[kubernetesusecases.GetResourceYAMLInput, []byte](t),
		UpgradeConnection: mocks.NewUseCase[realtimeusecases.UpgradeConnectionInput, bool](t),
		WatchResources:    mocks.NewUseCase[kubernetesusecases.WatchResourcesInput, struct{}](t),
		WatchEvents:       mocks.NewUseCase[kubernetesusecases.WatchEventsInput, struct{}](t),
		Reconcile:         mocks.NewUseCase[kubernetesusecases.ReconcileInput, struct{}](t),
		Suspend:           mocks.NewUseCase[kubernetesusecases.SuspendUseCaseInput, struct{}](t),
		Resume:            mocks.NewUseCase[kubernetesusecases.ResumeUseCaseInput, struct{}](t),
		GetEvents:         mocks.NewUseCase[kubernetesusecases.GetEventsInput, []kubernetes.Event](t),
		GetTrivyFindings:  mocks.NewUseCase[kubernetesusecases.GetTrivyFindingsInput, kubernetesusecases.TrivyFindings](t),
		WatchMetrics:      mocks.NewUseCase[metricsusecases.WatchMetricsInput, struct{}](t),
	}
	rt := mocks.NewRealtimeService(t)
	rt.On("RegisterListener", mock.Anything).Return()
	mcpSrv := mcpapi.NewMCPServer(uc.GetResourceYAML, uc.Reconcile, uc.Suspend, uc.Resume, uc.GetEvents, mocks.NewKubeStore(t), mocks.NewMetricsService(t))
	events := uc.GetEvents.(*mocks.UseCase[kubernetesusecases.GetEventsInput, []kubernetes.Event])
	return createRouter("", uc, rt, mcpSrv), events
}

func TestRouter_MCPRejectsOversizedBody(t *testing.T) {
	r, _ := newTestRouter(t)
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(make([]byte, 2<<20)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)

	assert.Contains(t, rec.Body.String(), "request body too large")
}

func TestRouter_APIRoutesServeThroughTimeoutHandler(t *testing.T) {
	r, events := newTestRouter(t)
	events.On("Execute", mock.Anything, kubernetesusecases.GetEventsInput{}).Return([]kubernetes.Event{}, nil)
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/events", nil))

	require.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, "[]", rec.Body.String())
}

func TestWithoutWriteDeadline_StreamOutlivesServerTimeout(t *testing.T) {
	const timeout = 100 * time.Millisecond
	slow := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(2 * timeout)
		_, _ = w.Write([]byte("late"))
	})
	get := func(h http.Handler) (string, error) {
		r := chi.NewRouter()
		r.Use(middleware.Logger) // wraps the writer, as in production
		r.Handle("/", h)
		srv := httptest.NewUnstartedServer(r)
		srv.Config.WriteTimeout = timeout
		srv.Start()
		defer srv.Close()
		resp, err := http.Get(srv.URL)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		return string(body), err
	}

	_, err := get(slow)
	assert.Error(t, err)

	body, err := get(withoutWriteDeadline(slow))
	assert.NoError(t, err)
	assert.Equal(t, "late", body)
}
