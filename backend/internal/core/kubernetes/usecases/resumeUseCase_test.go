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

func TestResumeUseCase_Success(t *testing.T) {
	store := mocks.NewKubeStore(t)
	flux := mocks.NewFluxService(t)

	res := &kube.Resource{UID: "hr-uid", Kind: "HelmRelease", FluxMetadata: kube.FluxMetadata{IsSuspended: true}}
	store.On("GetResourceByUID", "hr-uid").Return(res)
	flux.On("Resume", mock.Anything, *res).Return(res, nil)
	store.On("SetSuspended", "hr-uid", false).Return(true)

	uc := NewResumeUseCase(flux, store)
	_, err := uc.Execute(context.Background(), ResumeUseCaseInput{UID: "hr-uid"})

	require.NoError(t, err)
	store.AssertCalled(t, "SetSuspended", "hr-uid", false)
}

func TestResumeUseCase_ResourceNotFound(t *testing.T) {
	store := mocks.NewKubeStore(t)
	flux := mocks.NewFluxService(t)

	store.On("GetResourceByUID", "missing").Return((*kube.Resource)(nil))

	uc := NewResumeUseCase(flux, store)
	_, err := uc.Execute(context.Background(), ResumeUseCaseInput{UID: "missing"})

	assert.ErrorContains(t, err, "not found")
	flux.AssertNotCalled(t, "Resume")
}

func TestResumeUseCase_ResumeFailed(t *testing.T) {
	store := mocks.NewKubeStore(t)
	flux := mocks.NewFluxService(t)

	res := &kube.Resource{UID: "hr-uid", Kind: "HelmRelease"}
	store.On("GetResourceByUID", "hr-uid").Return(res)
	flux.On("Resume", mock.Anything, *res).Return((*kube.Resource)(nil), errors.New("not found"))

	uc := NewResumeUseCase(flux, store)
	_, err := uc.Execute(context.Background(), ResumeUseCaseInput{UID: "hr-uid"})

	assert.ErrorContains(t, err, "failed to resume")
}

func TestResumeUseCase_WrapsFluxErrorForUnwrapping(t *testing.T) {
	store := mocks.NewKubeStore(t)
	flux := mocks.NewFluxService(t)

	res := &kube.Resource{UID: "ks-uid", Kind: "Kustomization"}
	store.On("GetResourceByUID", "ks-uid").Return(res)
	apiErr := apierrors.NewNotFound(schema.GroupResource{Resource: "kustomizations"}, "ks")
	flux.On("Resume", mock.Anything, *res).Return((*kube.Resource)(nil), apiErr)

	uc := NewResumeUseCase(flux, store)
	_, err := uc.Execute(context.Background(), ResumeUseCaseInput{UID: "ks-uid"})

	assert.ErrorIs(t, err, apiErr)
}
