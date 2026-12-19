package kubernetesusecases

import (
	"context"
	"errors"
	"github.com/stretchr/testify/mock"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/timp4w/phi/internal/core/kubernetes"
	mocks "github.com/timp4w/phi/internal/testing/testdata"
)

func TestGetEventsUseCaseExecuteSuccess(t *testing.T) {
	mockKubeSvc := mocks.NewKubeService(t)

	expectedEvents := []kubernetes.Event{
		{
			UID:           "123",
			Kind:          "Pod",
			Name:          "mypod",
			Namespace:     "default",
			Reason:        "Started",
			Message:       "Container started",
			Source:        "kubelet",
			Type:          "Normal",
			FirstObserved: time.Now().Add(-10 * time.Minute),
			LastObserved:  time.Now(),
			Count:         1,
			ResourceUID:   "res-123",
		},
	}
	mockKubeSvc.On("GetEvents", mock.Anything).Return(expectedEvents, nil)

	useCase := NewGetEventsUseCase(mockKubeSvc)
	result, err := useCase.Execute(context.Background(), struct{}{})

	assert.NoError(t, err)
	assert.Equal(t, expectedEvents, result)
	mockKubeSvc.AssertExpectations(t)
}

func TestGetEventsUseCaseExecuteError(t *testing.T) {
	mockKubeSvc := mocks.NewKubeService(t)
	mockKubeSvc.On("GetEvents", mock.Anything).Return([]kubernetes.Event{}, errors.New("kube error"))

	useCase := NewGetEventsUseCase(mockKubeSvc)
	result, err := useCase.Execute(context.Background(), struct{}{})

	assert.Error(t, err)
	assert.Nil(t, result)
	mockKubeSvc.AssertExpectations(t)
}
