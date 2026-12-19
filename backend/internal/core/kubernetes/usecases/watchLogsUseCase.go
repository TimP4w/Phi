package kubernetesusecases

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/timp4w/phi/internal/core/kubernetes"
	"github.com/timp4w/phi/internal/core/logging"
	"github.com/timp4w/phi/internal/core/realtime"
	shared "github.com/timp4w/phi/internal/core/shared"
)

type WatchLogsUseCase struct {
	kubeService     kubernetes.KubeService
	realtimeService realtime.RealtimeService
	mu              sync.Mutex
	watchers        map[string]context.CancelFunc
	kubeStore       kubernetes.KubeStore
	logger          logging.PhiLogger
}

type WatchLogsUseCaseInput struct {
	ClientID   string
	ResourceID string
	Stop       bool // ends the client's current log stream; ResourceID is ignored
}

func NewWatchLogsUseCase(
	RealtimeService realtime.RealtimeService,
	KubeService kubernetes.KubeService,
	KubeStore kubernetes.KubeStore,
) shared.UseCase[WatchLogsUseCaseInput, struct{}] {
	return &WatchLogsUseCase{
		realtimeService: RealtimeService,
		watchers:        make(map[string]context.CancelFunc),
		kubeService:     KubeService,
		kubeStore:       KubeStore,
		logger:          *logging.Logger(),
	}
}

func (uc *WatchLogsUseCase) Execute(_ context.Context, in WatchLogsUseCaseInput) (struct{}, error) {
	logger := uc.logger.WithFields(map[string]any{
		"client_id":   in.ClientID,
		"resource_id": in.ResourceID,
	})

	if in.Stop {
		uc.stop(in.ClientID)
		return struct{}{}, nil
	}

	logger.Debug("Client subscribed to logs")

	pod := uc.kubeStore.GetResourceByUID(in.ResourceID)
	if pod == nil {
		logger.Error("Resource not found")
		return struct{}{}, kubernetes.ErrNotFound
	}
	if pod.Kind != "Pod" {
		logger.WithField("kind", pod.Kind).Error("Resource is not a pod")
		return struct{}{}, fmt.Errorf("resource is not a pod")
	}

	uc.mu.Lock()
	if cancel, exists := uc.watchers[in.ClientID]; exists {
		logger.Debug("Client was already subscribed to logs, canceling previous subscription")
		cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	uc.watchers[in.ClientID] = cancel
	uc.mu.Unlock()

	connected := uc.realtimeService.AddConnectionListener(realtime.Listener{
		ID:       in.ClientID,
		ClientID: in.ClientID,
		OnClose: func(clientID string) {
			if clientID == in.ClientID {
				uc.stop(clientID)
			}
		},
	})
	if !connected {
		uc.stop(in.ClientID)
		return struct{}{}, nil
	}

	logger.WithFields(map[string]any{
		"pod_name":      pod.Name,
		"pod_namespace": pod.Namespace,
	}).Info("Starting log watch")

	go func() {
		err := uc.kubeService.WatchLogs(ctx, *pod, func(logEntry kubernetes.KubeLog) {
			uc.onLog(in.ClientID, in.ResourceID, logEntry)
		})
		if err != nil {
			logger.WithError(err).Warn("Log watch ended with error")
		}
	}()

	return struct{}{}, nil
}

func (uc *WatchLogsUseCase) stop(clientID string) {
	uc.mu.Lock()
	if cancel, exists := uc.watchers[clientID]; exists {
		cancel()
		delete(uc.watchers, clientID)
	}
	uc.mu.Unlock()
	uc.realtimeService.RemoveConnectionListener(clientID)
	uc.logger.WithClient(clientID).Debug("Cancelled log subscription")
}

func (uc *WatchLogsUseCase) onLog(clientID string, uid string, log kubernetes.KubeLog) error {
	message := LogMessage{
		UID:       uid,
		Timestamp: log.Timestamp,
		Log:       log.Message,
		Container: log.Container,
	}

	uc.logger.
		WithField("resource_id", uid).
		WithField("container", log.Container).
		Debug("Received log entry")

	return uc.realtimeService.SendMessage(realtime.Message{
		Type:    realtime.LOG,
		Message: message,
	}, clientID)
}

type LogMessage struct {
	Log       string    `json:"log"`
	UID       string    `json:"uid"`
	Container string    `json:"container"`
	Timestamp time.Time `json:"timestamp"`
}
