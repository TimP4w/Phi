package kubernetesusecases

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	kube "github.com/timp4w/phi/internal/core/kubernetes"
	"github.com/timp4w/phi/internal/core/logging"
	"github.com/timp4w/phi/internal/core/realtime"
	mocks "github.com/timp4w/phi/internal/testing/testdata"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func makeWatchLogsUseCase(t *testing.T) (*WatchLogsUseCase, *mocks.KubeService, *mocks.KubeStore, *mocks.RealtimeService) {
	kubeSvc := mocks.NewKubeService(t)
	store := mocks.NewKubeStore(t)
	rtSvc := mocks.NewRealtimeService(t)

	uc := NewWatchLogsUseCase(rtSvc, kubeSvc, store).(*WatchLogsUseCase)
	return uc, kubeSvc, store, rtSvc
}

func TestWatchLogsUseCase_ResourceNotFound(t *testing.T) {
	uc, _, store, rtSvc := makeWatchLogsUseCase(t)

	store.On("GetResourceByUID", "missing").Return((*kube.Resource)(nil))

	_, err := uc.Execute(context.Background(), WatchLogsUseCaseInput{ClientID: "c1", ResourceID: "missing"})

	assert.ErrorIs(t, err, kube.ErrNotFound)
	rtSvc.AssertNotCalled(t, "AddConnectionListener")
}

func TestWatchLogsUseCase_WatchErrorIsLogged(t *testing.T) {
	uc, kubeSvc, store, rtSvc := makeWatchLogsUseCase(t)
	core, logs := observer.New(zap.WarnLevel)
	uc.logger = logging.PhiLogger{SugaredLogger: zap.New(core).Sugar()}

	pod := &kube.Resource{UID: "pod-uid", Kind: "Pod", Name: "my-pod", Namespace: "default"}
	store.On("GetResourceByUID", "pod-uid").Return(pod)
	rtSvc.On("AddConnectionListener", mock.Anything).Return(true)
	kubeSvc.On("WatchLogs", mock.Anything, *pod, mock.Anything).Return(errors.New("stream closed"))

	_, err := uc.Execute(context.Background(), WatchLogsUseCaseInput{ClientID: "c1", ResourceID: "pod-uid"})
	require.NoError(t, err)

	require.Eventually(t, func() bool { return logs.Len() == 1 }, time.Second, 10*time.Millisecond)
	entry := logs.All()[0]
	assert.Equal(t, "Log watch ended with error", entry.Message)
	fields := entry.ContextMap()
	assert.Equal(t, "c1", fields["client_id"])
	assert.Equal(t, "pod-uid", fields["resource_id"])
	assert.Equal(t, "stream closed", fields["error"])
}

func TestWatchLogsUseCase_NotAPod(t *testing.T) {
	uc, _, store, rtSvc := makeWatchLogsUseCase(t)

	res := &kube.Resource{UID: "deploy-uid", Kind: "Deployment"}
	store.On("GetResourceByUID", "deploy-uid").Return(res)

	_, err := uc.Execute(context.Background(), WatchLogsUseCaseInput{ClientID: "c1", ResourceID: "deploy-uid"})

	assert.ErrorContains(t, err, "not a pod")
	rtSvc.AssertNotCalled(t, "AddConnectionListener")
}

func TestWatchLogsUseCase_Success(t *testing.T) {
	uc, kubeSvc, store, rtSvc := makeWatchLogsUseCase(t)

	pod := &kube.Resource{UID: "pod-uid", Kind: "Pod", Name: "my-pod", Namespace: "default"}
	store.On("GetResourceByUID", "pod-uid").Return(pod)
	rtSvc.On("AddConnectionListener", mock.Anything).Return(true)

	started := make(chan struct{})
	kubeSvc.On("WatchLogs", mock.Anything, *pod, mock.Anything).
		Run(func(args mock.Arguments) {
			close(started)
			ctx := args.Get(0).(context.Context)
			<-ctx.Done()
		}).
		Return(nil)

	_, err := uc.Execute(context.Background(), WatchLogsUseCaseInput{ClientID: "c1", ResourceID: "pod-uid"})
	require.NoError(t, err)

	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("WatchLogs goroutine did not start")
	}
}

func TestWatchLogsUseCase_CancelsPreviousSubscription(t *testing.T) {
	uc, kubeSvc, store, rtSvc := makeWatchLogsUseCase(t)

	pod := &kube.Resource{UID: "pod-uid", Kind: "Pod", Name: "my-pod", Namespace: "default"}
	store.On("GetResourceByUID", "pod-uid").Return(pod)
	rtSvc.On("AddConnectionListener", mock.Anything).Return(true)

	firstStarted := make(chan struct{})
	firstCancelled := make(chan struct{})
	secondStarted := make(chan struct{})

	kubeSvc.On("WatchLogs", mock.Anything, *pod, mock.Anything).
		Once().
		Run(func(args mock.Arguments) {
			close(firstStarted)
			ctx := args.Get(0).(context.Context)
			<-ctx.Done()
			close(firstCancelled)
		}).
		Return(nil)

	kubeSvc.On("WatchLogs", mock.Anything, *pod, mock.Anything).
		Once().
		Run(func(args mock.Arguments) {
			close(secondStarted)
			ctx := args.Get(0).(context.Context)
			<-ctx.Done()
		}).
		Return(nil)

	_, err := uc.Execute(context.Background(), WatchLogsUseCaseInput{ClientID: "c1", ResourceID: "pod-uid"})
	require.NoError(t, err)

	// Ensure first goroutine is running before triggering second Execute
	select {
	case <-firstStarted:
	case <-time.After(time.Second):
		t.Fatal("first subscription did not start")
	}

	_, err = uc.Execute(context.Background(), WatchLogsUseCaseInput{ClientID: "c1", ResourceID: "pod-uid"})
	require.NoError(t, err)

	select {
	case <-firstCancelled:
	case <-time.After(time.Second):
		t.Fatal("first subscription was not cancelled")
	}

	select {
	case <-secondStarted:
	case <-time.After(time.Second):
		t.Fatal("second subscription did not start")
	}
}

func TestWatchLogsUseCase_OnLog_SendsToSubscribingClientOnly(t *testing.T) {
	uc, _, _, rtSvc := makeWatchLogsUseCase(t)

	rtSvc.On("SendMessage", mock.MatchedBy(func(msg realtime.Message) bool {
		return msg.Type == realtime.LOG
	}), "c1").Return(nil)

	uc.onLog("c1", "pod-uid", kube.KubeLog{
		Message:   "hello world",
		Container: "main",
		Timestamp: time.Now(),
	})

	rtSvc.AssertExpectations(t)
	rtSvc.AssertNotCalled(t, "Broadcast")
}

func TestWatchLogsUseCase_OnCloseRemovesListener(t *testing.T) {
	uc, kubeSvc, store, rtSvc := makeWatchLogsUseCase(t)
	pod := &kube.Resource{UID: "pod-uid", Kind: "Pod", Name: "my-pod", Namespace: "default"}
	store.On("GetResourceByUID", pod.UID).Return(pod)

	var listener realtime.Listener
	started := make(chan struct{})
	rtSvc.On("AddConnectionListener", mock.Anything).Run(func(args mock.Arguments) {
		listener = args.Get(0).(realtime.Listener)
	}).Return(true)
	rtSvc.On("RemoveConnectionListener", "c1").Return()
	kubeSvc.On("WatchLogs", mock.Anything, *pod, mock.Anything).Run(func(args mock.Arguments) {
		close(started)
		<-args.Get(0).(context.Context).Done()
	}).Return(nil)

	_, err := uc.Execute(context.Background(), WatchLogsUseCaseInput{ClientID: "c1", ResourceID: pod.UID})
	require.NoError(t, err)
	require.NotNil(t, listener.OnClose)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("WatchLogs goroutine did not start")
	}
	listener.OnClose("c1")

	rtSvc.AssertCalled(t, "RemoveConnectionListener", "c1")
	uc.mu.Lock()
	_, exists := uc.watchers["c1"]
	uc.mu.Unlock()
	assert.False(t, exists)
}

func TestWatchLogsUseCase_StopCancelsStream(t *testing.T) {
	uc, _, _, rtSvc := makeWatchLogsUseCase(t)
	rtSvc.On("RemoveConnectionListener", "c1").Return()
	ctx, cancel := context.WithCancel(context.Background())
	uc.watchers["c1"] = cancel

	_, err := uc.Execute(context.Background(), WatchLogsUseCaseInput{ClientID: "c1", Stop: true})

	require.NoError(t, err)
	assert.ErrorIs(t, ctx.Err(), context.Canceled)
	assert.Empty(t, uc.watchers)
}

func TestWatchLogsUseCase_ClientGoneBeforeSubscribing(t *testing.T) {
	uc, kubeSvc, store, rtSvc := makeWatchLogsUseCase(t)
	store.On("GetResourceByUID", "pod-uid").Return(&kube.Resource{UID: "pod-uid", Kind: "Pod"})
	rtSvc.On("AddConnectionListener", mock.Anything).Return(false)
	rtSvc.On("RemoveConnectionListener", "c1").Return()

	_, err := uc.Execute(context.Background(), WatchLogsUseCaseInput{ClientID: "c1", ResourceID: "pod-uid"})

	require.NoError(t, err)
	assert.Empty(t, uc.watchers)
	kubeSvc.AssertNotCalled(t, "WatchLogs", mock.Anything, mock.Anything, mock.Anything)
}
