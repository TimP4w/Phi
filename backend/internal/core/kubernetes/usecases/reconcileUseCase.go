package kubernetesusecases

import (
	"context"
	"fmt"

	"github.com/timp4w/phi/internal/core/kubernetes"
	"github.com/timp4w/phi/internal/core/logging"

	shared "github.com/timp4w/phi/internal/core/shared"
)

type ReconcileInput struct {
	ResourceUid string
}

type ReconcileUseCase struct {
	fluxService kubernetes.FluxService
	kubeStore   kubernetes.KubeStore
	logger      logging.PhiLogger
}

func NewReconcileUseCase(FluxService kubernetes.FluxService, KubeStore kubernetes.KubeStore) shared.UseCase[ReconcileInput, struct{}] {
	return &ReconcileUseCase{
		fluxService: FluxService,
		kubeStore:   KubeStore,
		logger:      *logging.Logger(),
	}
}

func (uc *ReconcileUseCase) Execute(ctx context.Context, in ReconcileInput) (struct{}, error) {
	logger := uc.logger.WithField(string(logging.ResourceUID), in.ResourceUid)

	el := uc.kubeStore.GetResourceByUID(in.ResourceUid)
	if el == nil {
		logger.Warn("Resource not found")
		return struct{}{}, fmt.Errorf("resource with uid %s not found: %w", in.ResourceUid, kubernetes.ErrNotFound)
	}
	_, err := uc.fluxService.Reconcile(ctx, *el)
	if err != nil {
		logger.WithError(err).Warn("Failed to reconcile resource")
		return struct{}{}, fmt.Errorf("failed to reconcile resource: %w", err)
	}

	// Optimistically update resource state under the store lock to avoid a data
	// race with informer-driven UpdateResource writes.
	uc.kubeStore.SetReconciling(in.ResourceUid, true)
	logger.Debug("Resource optimistically reconciled")
	return struct{}{}, nil
}
