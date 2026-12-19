package kubernetesusecases

import (
	"context"
	"errors"
	"github.com/stretchr/testify/mock"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	kube "github.com/timp4w/phi/internal/core/kubernetes"
	mocks "github.com/timp4w/phi/internal/testing/testdata"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

func TestReconcileUseCase_Success(t *testing.T) {
	store := mocks.NewKubeStore(t)
	flux := mocks.NewFluxService(t)

	res := &kube.Resource{UID: "ks-uid", Kind: "Kustomization"}
	store.On("GetResourceByUID", "ks-uid").Return(res)
	flux.On("Reconcile", mock.Anything, *res).Return(res, nil)
	store.On("SetReconciling", "ks-uid", true).Return(true)

	uc := NewReconcileUseCase(flux, store)
	_, err := uc.Execute(context.Background(), ReconcileInput{ResourceUid: "ks-uid"})

	require.NoError(t, err)
	store.AssertCalled(t, "SetReconciling", "ks-uid", true)
	store.AssertExpectations(t)
	flux.AssertExpectations(t)
}

func TestReconcileUseCase_ResourceNotFound(t *testing.T) {
	store := mocks.NewKubeStore(t)
	flux := mocks.NewFluxService(t)

	store.On("GetResourceByUID", "missing").Return((*kube.Resource)(nil))

	uc := NewReconcileUseCase(flux, store)
	_, err := uc.Execute(context.Background(), ReconcileInput{ResourceUid: "missing"})

	assert.ErrorContains(t, err, "not found")
	flux.AssertNotCalled(t, "Reconcile")
}

func TestReconcileUseCase_ReconcileFailed(t *testing.T) {
	store := mocks.NewKubeStore(t)
	flux := mocks.NewFluxService(t)

	res := &kube.Resource{UID: "ks-uid", Kind: "Kustomization"}
	store.On("GetResourceByUID", "ks-uid").Return(res)
	flux.On("Reconcile", mock.Anything, *res).Return((*kube.Resource)(nil), errors.New("api error"))

	uc := NewReconcileUseCase(flux, store)
	_, err := uc.Execute(context.Background(), ReconcileInput{ResourceUid: "ks-uid"})

	assert.ErrorContains(t, err, "failed to reconcile")
}

func TestReconcileUseCase_WrapsFluxErrorForUnwrapping(t *testing.T) {
	store := mocks.NewKubeStore(t)
	flux := mocks.NewFluxService(t)

	res := &kube.Resource{UID: "ks-uid", Kind: "Kustomization"}
	store.On("GetResourceByUID", "ks-uid").Return(res)
	apiErr := apierrors.NewNotFound(schema.GroupResource{Resource: "kustomizations"}, "ks")
	flux.On("Reconcile", mock.Anything, *res).Return((*kube.Resource)(nil), apiErr)

	uc := NewReconcileUseCase(flux, store)
	_, err := uc.Execute(context.Background(), ReconcileInput{ResourceUid: "ks-uid"})

	assert.ErrorIs(t, err, apiErr)
}
