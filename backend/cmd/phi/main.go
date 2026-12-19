// @title Phi API
// @version 1.0
// @description API for managing Kubernetes resources
// @BasePath /
// @schemes http
// @host localhost:8080
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/timp4w/phi/internal/core/logging"
	"go.uber.org/fx"

	httpSwagger "github.com/swaggo/http-swagger"

	_ "github.com/timp4w/phi/docs"
	controllers "github.com/timp4w/phi/internal/api/http"
	mcpapi "github.com/timp4w/phi/internal/api/mcp"
	wscontrollers "github.com/timp4w/phi/internal/api/ws"
	"github.com/timp4w/phi/internal/config"
	"github.com/timp4w/phi/internal/core/kubernetes"
	kubernetesusecases "github.com/timp4w/phi/internal/core/kubernetes/usecases"
	metricsusecases "github.com/timp4w/phi/internal/core/metrics/usecases"
	"github.com/timp4w/phi/internal/core/realtime"
	realtimeusecases "github.com/timp4w/phi/internal/core/realtime/usecases"
	shared "github.com/timp4w/phi/internal/core/shared"
	kubeInfra "github.com/timp4w/phi/internal/infrastructure/kubernetes"
	prometheusInfra "github.com/timp4w/phi/internal/infrastructure/prometheus"
	websocket "github.com/timp4w/phi/internal/infrastructure/websockets"
)

const (
	apiRequestTimeout = 15 * time.Second
	writeTimeout      = 30 * time.Second // above apiRequestTimeout, so its reply still gets out
	mcpMaxBodyBytes   = 1 << 20
)

type UseCases struct {
	fx.In
	WatchLogs         shared.UseCase[kubernetesusecases.WatchLogsUseCaseInput, struct{}]
	GetResourceYAML   shared.UseCase[kubernetesusecases.GetResourceYAMLInput, []byte]
	UpgradeConnection shared.UseCase[realtimeusecases.UpgradeConnectionInput, bool]
	WatchResources    shared.UseCase[kubernetesusecases.WatchResourcesInput, struct{}]
	WatchEvents       shared.UseCase[kubernetesusecases.WatchEventsInput, struct{}]
	Reconcile         shared.UseCase[kubernetesusecases.ReconcileInput, struct{}]
	Suspend           shared.UseCase[kubernetesusecases.SuspendUseCaseInput, struct{}]
	Resume            shared.UseCase[kubernetesusecases.ResumeUseCaseInput, struct{}]
	GetEvents         shared.UseCase[kubernetesusecases.GetEventsInput, []kubernetes.Event]
	GetTrivyFindings  shared.UseCase[kubernetesusecases.GetTrivyFindingsInput, kubernetesusecases.TrivyFindings]
	WatchMetrics      shared.UseCase[metricsusecases.WatchMetricsInput, struct{}]
}

func main() {
	port := flag.String("port", "8080", "Server port")
	logJSON := flag.Bool("log-json", false, "Enable JSON logging")

	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid configuration:\n%v\n", err)
		os.Exit(1)
	}

	logging.Init(logging.Config{
		Level:       cfg.LogLevel,
		Development: cfg.Dev,
		JSON:        *logJSON,
	})
	defer logging.Sync()

	logging.Logger().Info("Starting Phi application")

	app := fx.New(
		fx.Supply(cfg),
		fx.Provide(
			// Service providers
			kubeInfra.NewKubeServiceImpl,
			kubernetes.NewKubeStoreImpl,
			websocket.NewWebSocketManager,
			kubernetes.NewFluxServiceImpl,
			prometheusInfra.NewClient,
			prometheusInfra.NewMetricsService,

			// Usecase providers
			kubernetesusecases.NewWatchLogsUseCase,
			kubernetesusecases.NewGetResourceYAMLUseCase,
			realtimeusecases.NewUpgradeConnectionUseCase,
			kubernetesusecases.NewReconcileUseCase,
			kubernetesusecases.NewSuspendUseCase,
			kubernetesusecases.NewResumeUseCase,
			kubernetesusecases.NewGetEventsUseCase,
			kubernetesusecases.NewGetTrivyFindingsUseCase,
			kubernetesusecases.NewWatchResourcesUseCase,
			kubernetesusecases.NewWatchEventsUseCase,
			metricsusecases.NewWatchMetricsUseCase,

			fx.Annotate(
				func() *string { return port },
				fx.ResultTags(`name:"port"`),
			),
		),
		fx.Provide(mcpapi.NewMCPServer),
		fx.Invoke(registerApp),
	)
	app.Run()
}

func registerApp(cfg config.Config, useCases UseCases, realtimeService realtime.RealtimeService, mcpSrv *mcpapi.MCPServer, lifecycle fx.Lifecycle, p struct {
	fx.In
	Port *string `name:"port"`
}) {
	logging.Logger().Info("Registering application components")
	initBackgroundTasks(useCases)
	r := createRouter(cfg.AllowedOrigin, useCases, realtimeService, mcpSrv)
	registerServerLifecycle(lifecycle, r, *p.Port)
}

// initBackgroundTasks starts necessary background use cases
func initBackgroundTasks(uc UseCases) {
	logger := logging.Logger()
	logger.Info("Initializing background tasks")

	logger.Debug("Starting resource watching")
	if _, err := uc.WatchResources.Execute(context.Background(), struct{}{}); err != nil {
		logger.WithError(err).Error("Failed to start resource watchers; store will stay empty")
	}

	logger.Debug("Starting events watching")
	uc.WatchEvents.Execute(context.Background(), struct{}{})

	logger.Info("All background tasks initialized")
}

// createRouter initializes and configures the HTTP router
func createRouter(allowedOrigin string, uc UseCases, realtimeService realtime.RealtimeService, mcpSrv *mcpapi.MCPServer) *chi.Mux {
	logger := logging.Logger()
	logger.Info("Creating router")

	r := chi.NewRouter()

	// Middleware
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(corsMiddleware(allowedOrigin))

	// Register API controllers and routes
	registerAPIRoutes(r, uc, realtimeService, mcpSrv)

	return r
}

// same-origin by default, override with PHI_ALLOWED_ORIGIN
func corsMiddleware(allowedOrigin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if allowedOrigin != "" {
				w.Header().Set("Access-Control-Allow-Origin", allowedOrigin)
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Accept, Origin, X-Requested-With")
				// The response varies by Origin once a specific origin is configured.
				if allowedOrigin != "*" {
					w.Header().Add("Vary", "Origin")
				}
			}
			if r.Method == "OPTIONS" {
				w.WriteHeader(http.StatusOK)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func registerAPIRoutes(r *chi.Mux, uc UseCases, realtimeService realtime.RealtimeService, mcpSrv *mcpapi.MCPServer) {
	staticController := controllers.NewStaticController()
	resourceController := controllers.NewResourceController(
		uc.GetResourceYAML,
		uc.Reconcile,
		uc.Suspend,
		uc.Resume,
		uc.GetEvents,
		uc.GetTrivyFindings,
	)
	realtimeController := controllers.NewRealtimeController(uc.UpgradeConnection)

	// Register WebSocket controllers
	wscontrollers.NewResourceWSController(uc.WatchLogs, realtimeService)
	wscontrollers.NewMetricsWSController(uc.WatchMetrics, realtimeService)

	// REST only: /ws is hijacked and /mcp holds a long-lived stream, so neither
	// may sit behind a response deadline.
	r.Group(func(api chi.Router) {
		api.Use(apiTimeout)
		resourceController.RegisterRoutes(api)
	})
	realtimeController.RegisterRoutes(r)
	staticController.RegisterRoutes(r)

	// Swagger documentation
	r.Handle("/swagger/*", httpSwagger.WrapHandler)

	r.Mount("/mcp", withoutWriteDeadline(http.MaxBytesHandler(mcpSrv.Handler(), mcpMaxBodyBytes)))
}

// withoutWriteDeadline exempts long-lived streams from the server's WriteTimeout.
func withoutWriteDeadline(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := http.NewResponseController(w).SetWriteDeadline(time.Time{}); err != nil {
			logging.Logger().WithError(err).Warn("Could not lift the write deadline")
		}
		next.ServeHTTP(w, r)
	})
}

func apiTimeout(next http.Handler) http.Handler {
	return http.TimeoutHandler(next, apiRequestTimeout, "request timed out")
}

func registerServerLifecycle(lifecycle fx.Lifecycle, router http.Handler, port string) {
	logger := logging.Logger().WithField("port", port)

	var server *http.Server

	lifecycle.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			server = &http.Server{
				Addr:              ":" + port,
				Handler:           router,
				ReadHeaderTimeout: 10 * time.Second,
				ReadTimeout:       15 * time.Second,
				WriteTimeout:      writeTimeout,
				IdleTimeout:       60 * time.Second,
			}

			go func() {
				logger.Info("Starting server")
				if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
					logger.WithError(err).Fatal("Could not start server")
				}
			}()
			return nil
		},
		OnStop: func(ctx context.Context) error {
			logger.Info("Shutting down server")
			return server.Shutdown(ctx)
		},
	})
}
