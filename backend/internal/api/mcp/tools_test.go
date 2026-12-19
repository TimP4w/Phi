package mcp

import (
	"context"
	"fmt"
	"github.com/stretchr/testify/mock"
	"testing"

	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	kube "github.com/timp4w/phi/internal/core/kubernetes"
	kubernetesusecases "github.com/timp4w/phi/internal/core/kubernetes/usecases"
	mocks "github.com/timp4w/phi/internal/testing/testdata"
)

// assertToolError asserts a tool reported failure to the caller as an error
// result rather than a Go error (which mcp-go would surface as a JSON-RPC
// internal error).
func assertToolError(t *testing.T, result *mcplib.CallToolResult, err error, substr string) {
	t.Helper()
	require.NoError(t, err)
	require.True(t, result.IsError)
	assert.Contains(t, result.Content[0].(mcplib.TextContent).Text, substr)
}

func TestListResources_NoFilter(t *testing.T) {
	store := mocks.NewKubeStore(t)
	store.On("GetResources").Return(map[string]*kube.Resource{
		"uid-1": {UID: "uid-1", Kind: "Kustomization", Name: "my-app", Namespace: "default", Status: kube.StatusSuccess, IsFluxManaged: true},
		"uid-2": {UID: "uid-2", Kind: "HelmRelease", Name: "redis", Namespace: "infra", Status: kube.StatusFailed, IsFluxManaged: true},
	})

	tools := &mcpTools{store: store}
	req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]interface{}{}}}

	result, err := tools.listResources(context.Background(), req)

	require.NoError(t, err)
	assert.Contains(t, result.Content[0].(mcplib.TextContent).Text, "Kustomization/my-app")
	assert.Contains(t, result.Content[0].(mcplib.TextContent).Text, "HelmRelease/redis")
}

func TestListResources_NamespaceFilter(t *testing.T) {
	store := mocks.NewKubeStore(t)
	store.On("GetResources").Return(map[string]*kube.Resource{
		"uid-1": {UID: "uid-1", Kind: "Kustomization", Name: "my-app", Namespace: "default", Status: kube.StatusSuccess},
		"uid-2": {UID: "uid-2", Kind: "HelmRelease", Name: "redis", Namespace: "infra", Status: kube.StatusFailed},
	})

	tools := &mcpTools{store: store}
	req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]interface{}{"namespace": "default"}}}

	result, err := tools.listResources(context.Background(), req)

	require.NoError(t, err)
	text := result.Content[0].(mcplib.TextContent).Text
	assert.Contains(t, text, "Kustomization/my-app")
	assert.NotContains(t, text, "HelmRelease/redis")
}

func TestListResources_NoResults(t *testing.T) {
	store := mocks.NewKubeStore(t)
	store.On("GetResources").Return(map[string]*kube.Resource{})

	tools := &mcpTools{store: store}
	req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]interface{}{}}}

	result, err := tools.listResources(context.Background(), req)

	require.NoError(t, err)
	assert.Contains(t, result.Content[0].(mcplib.TextContent).Text, "No resources found")
}

func TestGetResource_Success(t *testing.T) {
	store := mocks.NewKubeStore(t)
	yamlUC := mocks.NewUseCase[kubernetesusecases.GetResourceYAMLInput, []byte](t)

	res := &kube.Resource{
		UID: "ks-uid", Kind: "Kustomization", Name: "my-app", Namespace: "default",
		Status: kube.StatusFailed, IsFluxManaged: true,
		FluxMetadata: kube.FluxMetadata{IsSuspended: false},
		Conditions: []kube.Condition{
			{Type: "Ready", Status: "False", Reason: "ArtifactFailed", Message: "failed to get artifact"},
		},
	}
	store.On("GetResourceByUID", "ks-uid").Return(res)
	store.On("GetEventsByResourceUID", "ks-uid").Return([]kube.Event(nil))
	yamlUC.On("Execute", mock.Anything, kubernetesusecases.GetResourceYAMLInput{ResourceUid: "ks-uid"}).
		Return([]byte("apiVersion: kustomize.toolkit.fluxcd.io/v1\nkind: Kustomization\n"), nil)

	tools := &mcpTools{store: store, getResourceYAML: yamlUC}
	req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]interface{}{"uid": "ks-uid"}}}

	result, err := tools.getResource(context.Background(), req)

	require.NoError(t, err)
	text := result.Content[0].(mcplib.TextContent).Text
	assert.Contains(t, text, "Kustomization")
	assert.Contains(t, text, "ArtifactFailed")
	assert.Contains(t, text, "apiVersion: kustomize.toolkit.fluxcd.io/v1")
}

func TestGetResource_NotFound(t *testing.T) {
	store := mocks.NewKubeStore(t)
	store.On("GetResourceByUID", "missing").Return((*kube.Resource)(nil))

	tools := &mcpTools{store: store}
	req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]interface{}{"uid": "missing"}}}

	result, err := tools.getResource(context.Background(), req)

	assertToolError(t, result, err, "resource not found")
}

func TestGetResource_MissingUID(t *testing.T) {
	tools := &mcpTools{}
	req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]interface{}{}}}

	result, err := tools.getResource(context.Background(), req)

	assertToolError(t, result, err, "uid is required")
}

func TestGetTree_Success(t *testing.T) {
	store := mocks.NewKubeStore(t)

	// The store never nests Children on a stored Resource; parent→child links are
	// resolved on demand via FindChildrenResourcesByRef(parent.GetRef()).
	root := &kube.Resource{UID: "repo-uid", Kind: "GitRepository", Name: "flux-system", Status: kube.StatusSuccess}
	ks := kube.Resource{UID: "ks-uid", Kind: "Kustomization", Name: "my-app", Status: kube.StatusFailed}
	dep := kube.Resource{UID: "dep-uid", Kind: "Deployment", Name: "my-app", Status: kube.StatusSuccess}

	store.On("GetResourceByUID", "repo-uid").Return(root)
	store.On("FindChildrenResourcesByRef", root.GetRef()).Return([]kube.Resource{ks})
	store.On("FindChildrenResourcesByRef", ks.GetRef()).Return([]kube.Resource{dep})
	store.On("FindChildrenResourcesByRef", dep.GetRef()).Return([]kube.Resource(nil))

	tools := &mcpTools{store: store}
	req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]interface{}{"uid": "repo-uid"}}}

	result, err := tools.getTree(context.Background(), req)

	require.NoError(t, err)
	text := result.Content[0].(mcplib.TextContent).Text
	assert.Contains(t, text, "GitRepository/flux-system")
	assert.Contains(t, text, "Kustomization/my-app")
	assert.Contains(t, text, "Deployment/my-app")
}

func TestGetTree_NotFound(t *testing.T) {
	store := mocks.NewKubeStore(t)
	store.On("GetResourceByUID", "missing").Return((*kube.Resource)(nil))

	tools := &mcpTools{store: store}
	req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]interface{}{"uid": "missing"}}}

	result, err := tools.getTree(context.Background(), req)

	assertToolError(t, result, err, "resource not found")
}

func TestDiagnoseResource_WithFailures(t *testing.T) {
	store := mocks.NewKubeStore(t)

	res := &kube.Resource{
		UID: "ks-uid", Kind: "Kustomization", Name: "my-app", Namespace: "default",
		Status: kube.StatusFailed,
		Conditions: []kube.Condition{
			{Type: "Ready", Status: "False", Reason: "ArtifactFailed", Message: "failed to get artifact"},
			{Type: "Reconciling", Status: "True", Reason: "Progressing", Message: ""},
		},
		ParentIDs: []string{"repo-uid"},
	}
	parent := &kube.Resource{UID: "repo-uid", Kind: "GitRepository", Name: "flux-system", Status: kube.StatusSuccess}
	store.On("GetResourceByUID", "ks-uid").Return(res)
	store.On("GetEventsByResourceUID", "ks-uid").Return([]kube.Event{
		{Reason: "ReconcileFailed", Message: "failed to apply manifests"},
		{Reason: "ImagePulled", Message: "successfully pulled"},
	})
	store.On("GetResourceByUID", "repo-uid").Return(parent)

	tools := &mcpTools{store: store}
	req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]interface{}{"uid": "ks-uid"}}}

	result, err := tools.diagnoseResource(context.Background(), req)

	require.NoError(t, err)
	text := result.Content[0].(mcplib.TextContent).Text
	assert.Contains(t, text, "ArtifactFailed")
	assert.Contains(t, text, "ReconcileFailed")
	assert.NotContains(t, text, "ImagePulled")
	assert.Contains(t, text, "GitRepository/flux-system")
}

func diagnose(t *testing.T, res *kube.Resource) string {
	t.Helper()
	store := mocks.NewKubeStore(t)
	store.On("GetResourceByUID", res.UID).Return(res)
	store.On("GetEventsByResourceUID", res.UID).Return([]kube.Event(nil))
	tools := &mcpTools{store: store}
	req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]interface{}{"uid": res.UID}}}

	result, err := tools.diagnoseResource(context.Background(), req)

	require.NoError(t, err)
	return result.Content[0].(mcplib.TextContent).Text
}

func TestDiagnoseResource_HealthyNodeHasNoFailingConditions(t *testing.T) {
	text := diagnose(t, &kube.Resource{
		UID: "node-uid", Kind: "Node", Name: "worker-1", Status: kube.StatusSuccess,
		Conditions: []kube.Condition{
			{Type: "Ready", Status: "True", Reason: "KubeletReady"},
			{Type: "MemoryPressure", Status: "False", Reason: "KubeletHasSufficientMemory"},
			{Type: "DiskPressure", Status: "False", Reason: "KubeletHasNoDiskPressure"},
			{Type: "PIDPressure", Status: "False", Reason: "KubeletHasSufficientPID"},
			{Type: "NetworkUnavailable", Status: "False", Reason: "RouteCreated"},
		},
	})

	assert.Contains(t, text, "No failing conditions.")
	assert.NotContains(t, text, "MemoryPressure")
}

func TestDiagnoseResource_NegativePolarityTrueIsFailing(t *testing.T) {
	text := diagnose(t, &kube.Resource{
		UID: "ks-uid", Kind: "Kustomization", Name: "my-app", Status: kube.StatusFailed,
		Conditions: []kube.Condition{
			{Type: "Ready", Status: "True", Reason: "ReconciliationSucceeded"},
			{Type: "Stalled", Status: "True", Reason: "DependencyNotReady"},
		},
	})

	assert.Contains(t, text, "Failing Conditions:")
	assert.Contains(t, text, "Stalled: True")
	assert.NotContains(t, text, "Ready: True")
}

func TestDiagnoseResource_NotFound(t *testing.T) {
	store := mocks.NewKubeStore(t)
	store.On("GetResourceByUID", "missing").Return((*kube.Resource)(nil))

	tools := &mcpTools{store: store}
	req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]interface{}{"uid": "missing"}}}

	result, err := tools.diagnoseResource(context.Background(), req)

	assertToolError(t, result, err, "resource not found")
}

func TestGetEvents_NoFilter(t *testing.T) {
	eventsUC := mocks.NewUseCase[kubernetesusecases.GetEventsInput, []kube.Event](t)
	eventsUC.On("Execute", mock.Anything, kubernetesusecases.GetEventsInput{}).Return([]kube.Event{
		{Reason: "ReconcileFailed", Message: "failed", Namespace: "default", Name: "my-app"},
		{Reason: "Pulled", Message: "image pulled", Namespace: "default", Name: "other"},
	}, nil)

	tools := &mcpTools{getEventsUC: eventsUC}
	req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]interface{}{}}}

	result, err := tools.getEvents(context.Background(), req)

	require.NoError(t, err)
	text := result.Content[0].(mcplib.TextContent).Text
	assert.Contains(t, text, "ReconcileFailed")
	assert.Contains(t, text, "Pulled")
}

func TestGetEvents_NamespaceFilter(t *testing.T) {
	eventsUC := mocks.NewUseCase[kubernetesusecases.GetEventsInput, []kube.Event](t)
	eventsUC.On("Execute", mock.Anything, kubernetesusecases.GetEventsInput{}).Return([]kube.Event{
		{Reason: "ReconcileFailed", Message: "failed", Namespace: "default", Name: "my-app"},
		{Reason: "Pulled", Message: "image pulled", Namespace: "infra", Name: "other"},
	}, nil)

	tools := &mcpTools{getEventsUC: eventsUC}
	req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]interface{}{"namespace": "default"}}}

	result, err := tools.getEvents(context.Background(), req)

	require.NoError(t, err)
	text := result.Content[0].(mcplib.TextContent).Text
	assert.Contains(t, text, "ReconcileFailed")
	assert.NotContains(t, text, "Pulled")
}

func TestGetEvents_ServiceError(t *testing.T) {
	eventsUC := mocks.NewUseCase[kubernetesusecases.GetEventsInput, []kube.Event](t)
	eventsUC.On("Execute", mock.Anything, kubernetesusecases.GetEventsInput{}).Return([]kube.Event(nil), fmt.Errorf("k8s unavailable"))

	tools := &mcpTools{getEventsUC: eventsUC}
	req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]interface{}{}}}

	_, err := tools.getEvents(context.Background(), req)

	assert.ErrorContains(t, err, "failed to get events")
}

func TestReconcileResource_Success(t *testing.T) {
	reconcileUC := mocks.NewUseCase[kubernetesusecases.ReconcileInput, struct{}](t)
	reconcileUC.On("Execute", mock.Anything, kubernetesusecases.ReconcileInput{ResourceUid: "ks-uid"}).
		Return(struct{}{}, nil)

	tools := &mcpTools{reconcileUC: reconcileUC}
	req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]interface{}{"uid": "ks-uid"}}}

	result, err := tools.reconcileResource(context.Background(), req)

	require.NoError(t, err)
	assert.Contains(t, result.Content[0].(mcplib.TextContent).Text, "reconciliation triggered")
}

func TestReconcileResource_NotFound(t *testing.T) {
	reconcileUC := mocks.NewUseCase[kubernetesusecases.ReconcileInput, struct{}](t)
	reconcileUC.On("Execute", mock.Anything, kubernetesusecases.ReconcileInput{ResourceUid: "missing"}).
		Return(struct{}{}, fmt.Errorf("resource with uid missing not found"))

	tools := &mcpTools{reconcileUC: reconcileUC}
	req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]interface{}{"uid": "missing"}}}

	result, err := tools.reconcileResource(context.Background(), req)

	assertToolError(t, result, err, "not found")
}

func TestReconcileResource_MissingUID(t *testing.T) {
	tools := &mcpTools{}
	req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]interface{}{}}}

	result, err := tools.reconcileResource(context.Background(), req)

	assertToolError(t, result, err, "uid is required")
}

func TestSuspendResource_Success(t *testing.T) {
	suspendUC := mocks.NewUseCase[kubernetesusecases.SuspendUseCaseInput, struct{}](t)
	suspendUC.On("Execute", mock.Anything, kubernetesusecases.SuspendUseCaseInput{UID: "ks-uid"}).
		Return(struct{}{}, nil)

	tools := &mcpTools{suspendUC: suspendUC}
	req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]interface{}{"uid": "ks-uid"}}}

	result, err := tools.suspendResource(context.Background(), req)

	require.NoError(t, err)
	assert.Contains(t, result.Content[0].(mcplib.TextContent).Text, "suspended")
}

func TestSuspendResource_MissingUID(t *testing.T) {
	tools := &mcpTools{}
	req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]interface{}{}}}

	result, err := tools.suspendResource(context.Background(), req)

	assertToolError(t, result, err, "uid is required")
}

func TestResumeResource_Success(t *testing.T) {
	resumeUC := mocks.NewUseCase[kubernetesusecases.ResumeUseCaseInput, struct{}](t)
	resumeUC.On("Execute", mock.Anything, kubernetesusecases.ResumeUseCaseInput{UID: "ks-uid"}).
		Return(struct{}{}, nil)

	tools := &mcpTools{resumeUC: resumeUC}
	req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]interface{}{"uid": "ks-uid"}}}

	result, err := tools.resumeResource(context.Background(), req)

	require.NoError(t, err)
	assert.Contains(t, result.Content[0].(mcplib.TextContent).Text, "resumed")
}

func TestResumeResource_MissingUID(t *testing.T) {
	tools := &mcpTools{}
	req := mcplib.CallToolRequest{Params: mcplib.CallToolParams{Arguments: map[string]interface{}{}}}

	result, err := tools.resumeResource(context.Background(), req)

	assertToolError(t, result, err, "uid is required")
}
