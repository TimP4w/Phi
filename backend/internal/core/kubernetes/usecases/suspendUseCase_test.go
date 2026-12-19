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

func TestSuspendUseCase_Success(t *testing.T) {
	store := mocks.NewKubeStore(t)
	flux := mocks.NewFluxService(t)

	res := &kube.Resource{UID: "hr-uid", Kind: "HelmRelease"}
	store.On("GetResourceByUID", "hr-uid").Return(res)
	flux.On("Suspend", mock.Anything, *res).Return(res, nil)
	store.On("SetSuspended", "hr-uid", true).Return(true)

	uc := NewSuspendUseCase(flux, store)
	_, err := uc.Execute(context.Background(), SuspendUseCaseInput{UID: "hr-uid"})

	require.NoError(t, err)
	store.AssertCalled(t, "SetSuspended", "hr-uid", true)
}

func TestSuspendUseCase_ResourceNotFound(t *testing.T) {
	store := mocks.NewKubeStore(t)
	flux := mocks.NewFluxService(t)

	store.On("GetResourceByUID", "missing").Return((*kube.Resource)(nil))

	uc := NewSuspendUseCase(flux, store)
	_, err := uc.Execute(context.Background(), SuspendUseCaseInput{UID: "missing"})

	assert.ErrorContains(t, err, "not found")
	flux.AssertNotCalled(t, "Suspend")
}

func TestSuspendUseCase_SuspendFailed(t *testing.T) {
	store := mocks.NewKubeStore(t)
	flux := mocks.NewFluxService(t)

	res := &kube.Resource{UID: "hr-uid", Kind: "HelmRelease"}
	store.On("GetResourceByUID", "hr-uid").Return(res)
	flux.On("Suspend", mock.Anything, *res).Return((*kube.Resource)(nil), errors.New("conflict"))

	uc := NewSuspendUseCase(flux, store)
	_, err := uc.Execute(context.Background(), SuspendUseCaseInput{UID: "hr-uid"})

	assert.ErrorContains(t, err, "failed to suspend")
}

func TestSuspendUseCase_WrapsFluxErrorForUnwrapping(t *testing.T) {
	store := mocks.NewKubeStore(t)
	flux := mocks.NewFluxService(t)

	res := &kube.Resource{UID: "ks-uid", Kind: "Kustomization"}
	store.On("GetResourceByUID", "ks-uid").Return(res)
	apiErr := apierrors.NewNotFound(schema.GroupResource{Resource: "kustomizations"}, "ks")
	flux.On("Suspend", mock.Anything, *res).Return((*kube.Resource)(nil), apiErr)

	uc := NewSuspendUseCase(flux, store)
	_, err := uc.Execute(context.Background(), SuspendUseCaseInput{UID: "ks-uid"})

	assert.ErrorIs(t, err, apiErr)
}
