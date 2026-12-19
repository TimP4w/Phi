package kubernetes

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"

	"github.com/timp4w/phi/internal/core/kubernetes"

	fakeDynamic "k8s.io/client-go/dynamic/fake"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

func TestCrdToApiResource(t *testing.T) {
	crd := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "apiextensions.k8s.io/v1",
			"kind":       "CustomResourceDefinition",
			"metadata":   map[string]interface{}{"name": "widgets.example.com"},
			"spec": map[string]interface{}{
				"group": "example.com",
				"names": map[string]interface{}{
					"plural":   "widgets",
					"singular": "widget",
					"kind":     "Widget",
				},
				"versions": []interface{}{
					map[string]interface{}{"name": "v1alpha1", "served": true, "storage": false},
					map[string]interface{}{"name": "v1", "served": true, "storage": true},
				},
			},
		},
	}

	api, err := crdToApiResource(crd)

	assert.NoError(t, err)
	assert.Equal(t, "example.com", api.Group)
	assert.Equal(t, "v1", api.Version)
	assert.Equal(t, "widgets", api.Name)
	assert.Equal(t, "Widget", api.Kind)
}

func TestCrdToApiResource_MissingSpec(t *testing.T) {
	crd := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "apiextensions.k8s.io/v1",
			"kind":       "CustomResourceDefinition",
			"metadata":   map[string]interface{}{"name": "broken"},
		},
	}

	_, err := crdToApiResource(crd)

	assert.Error(t, err)
}

func normalizeYAML(yaml string) string {
	re := regexp.MustCompile(`(?m)^\s*creationTimestamp:.*\n?`)
	yaml = re.ReplaceAllString(yaml, "")
	yaml = strings.ReplaceAll(yaml, "\t", "  ")
	lines := strings.Split(yaml, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func TestKubeServiceImplGetResourceYAML(t *testing.T) {
	podName := "test"
	namespace := "test-ns"

	expectedYaml := normalizeYAML(describePodYAML(podName, namespace))
	podResource := NewPod(podName, namespace)

	// Setup mocks
	unstructuredPod := newUnstructuredPod("test", "test-ns")
	service := newTestKubeServiceImpl(unstructuredPod)

	yaml, err := service.GetResourceYAML(context.Background(), podResource)

	assert.NoError(t, err)
	assert.Equal(t, expectedYaml, normalizeYAML(string(yaml)))
}

func TestKubeServiceImplGetResourceYAMLRedactsSecret(t *testing.T) {
	name := "db-credentials"
	namespace := "test-ns"

	unstructuredSecret := newUnstructuredResource("Secret", "v1", name, namespace)
	unstructuredSecret.Object["data"] = map[string]interface{}{
		"username": "YWRtaW4=",
		"password": "c3VwZXItc2VjcmV0",
	}
	unstructuredSecret.Object["stringData"] = map[string]interface{}{
		"token": "plaintext-token",
	}
	metadata := unstructuredSecret.Object["metadata"].(map[string]interface{})
	metadata["annotations"] = map[string]interface{}{
		lastAppliedConfigAnnotation: `{"data":{"password":"c3VwZXItc2VjcmV0"}}`,
	}

	service := newTestKubeServiceImpl(unstructuredSecret)

	secretResource := kubernetes.Resource{
		Kind:      "Secret",
		Name:      name,
		Namespace: namespace,
		Version:   "v1",
		Group:     "",
		Resource:  "secrets",
	}

	out, err := service.GetResourceYAML(context.Background(), secretResource)

	assert.NoError(t, err)
	yamlStr := string(out)
	// Keys are preserved, values are redacted.
	assert.Contains(t, yamlStr, "username")
	assert.Contains(t, yamlStr, "password")
	assert.Contains(t, yamlStr, "token")
	assert.Contains(t, yamlStr, redactedValue)
	// No secret value or full-object annotation leaks through.
	assert.NotContains(t, yamlStr, "YWRtaW4=")
	assert.NotContains(t, yamlStr, "c3VwZXItc2VjcmV0")
	assert.NotContains(t, yamlStr, "plaintext-token")
	assert.NotContains(t, yamlStr, lastAppliedConfigAnnotation)
}

func TestKubeServiceImplGetResourceYAMLResourceNotFound(t *testing.T) {
	service := newTestKubeServiceImpl()

	podResource := NewPod("test", "default")

	_, err := service.GetResourceYAML(context.Background(), podResource)

	assert.Error(t, err)
	assert.ErrorIs(t, err, kubernetes.ErrNotFound)
	assert.True(t, apierrors.IsNotFound(err))
}

func TestKubeServiceImplGetResourceYAMLStripsManagedFields(t *testing.T) {
	pod := newUnstructuredPod("test", "test-ns")
	pod.Object["metadata"].(map[string]interface{})["managedFields"] = []interface{}{
		map[string]interface{}{"manager": "kubectl", "operation": "Apply"},
	}
	service := newTestKubeServiceImpl(pod)

	out, err := service.GetResourceYAML(context.Background(), NewPod("test", "test-ns"))

	assert.NoError(t, err)
	assert.NotContains(t, string(out), "managedFields")
	assert.NotContains(t, string(out), "object:")
}

func TestScanLogLinesHandlesLinesOver64KiB(t *testing.T) {
	long := strings.Repeat("x", 70*1024)
	input := "2025-01-01T00:00:00Z short\n2025-01-01T00:00:01Z " + long + "\n"

	var logs []kubernetes.KubeLog
	scanLogLines(context.Background(), strings.NewReader(input), "c", func(l kubernetes.KubeLog) {
		logs = append(logs, l)
	})

	require.Greater(t, len(logs), 2)
	assert.Equal(t, "short", logs[0].Message)
	var joined strings.Builder
	for _, l := range logs[1:] {
		joined.WriteString(l.Message)
	}
	assert.Equal(t, long, joined.String())
	for _, l := range logs {
		assert.Equal(t, "c", l.Container)
	}
}

func TestScanLogLinesKeepsTimestampAndCharactersAcrossChunks(t *testing.T) {
	long := "x" + strings.Repeat("é", 1500)
	var joined strings.Builder
	count := 0
	scanLogLines(context.Background(), strings.NewReader("2025-01-01T00:00:01Z "+long+"\n"), "c", func(l kubernetes.KubeLog) {
		count++
		assert.Equal(t, time.Date(2025, 1, 1, 0, 0, 1, 0, time.UTC), l.Timestamp)
		assert.True(t, utf8.ValidString(l.Message))
		joined.WriteString(l.Message)
	})
	assert.Greater(t, count, 1)
	assert.Equal(t, long, joined.String())
}

func TestScanLogLinesStopsWhenContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	called := false
	scanLogLines(ctx, strings.NewReader("2025-01-01T00:00:00Z a\n"), "c", func(kubernetes.KubeLog) { called = true })

	assert.False(t, called)
}

func TestKubeServiceImplWatchLogs(t *testing.T) {
	namespace := "default"
	podName := "test"
	containerName := "test-container"

	unstructuredPod := newUnstructuredPod(podName, namespace)

	service := newTestKubeServiceImpl(unstructuredPod)

	podResource := NewPod(podName, namespace)

	var logs []kubernetes.KubeLog
	err := service.WatchLogs(context.Background(), podResource, func(log kubernetes.KubeLog) {
		logs = append(logs, log)
	})

	assert.NoError(t, err)
	assert.Len(t, logs, 1)
	assert.Equal(t, "fake logs", logs[0].Message) // Can't change this https://github.com/kubernetes/kubernetes/issues/125590
	assert.Equal(t, containerName, logs[0].Container)
}

func TestKubeServiceImplWatchLogsResourceNotAPod(t *testing.T) {
	unstructuredPod := newUnstructuredResource("Deployment", "V1", "test-deployment", "test-ns")
	podResource := NewResource("Deployment", "test-deployment", "test-ns", "v1", "", "deployments")

	service := newTestKubeServiceImpl(unstructuredPod)

	var logs []kubernetes.KubeLog
	err := service.WatchLogs(context.Background(), podResource, func(log kubernetes.KubeLog) {
		logs = append(logs, log)
	})

	assert.Error(t, err)
	assert.Equal(t, err.Error(), "resource is not a pod")
}

func TestKubeServiceImplWatchResources(t *testing.T) {
	namespace := "default"
	podName := "test"
	existingPodName := "pre-existing"

	unstructuredPod := newUnstructuredPod(podName, namespace)

	// A pod that exists before the informers start must be delivered as an add
	// event during the initial cache sync (the store is populated this way).
	service := newTestKubeServiceImpl(newUnstructuredPod(existingPodName, namespace))

	apis := []kubernetes.ApiResource{{Name: "pods", Version: "v1", Group: "", Kind: "Pod"}}

	addCh := make(chan kubernetes.Resource, 8)
	updateCh := make(chan kubernetes.Resource, 8)
	deleteCh := make(chan kubernetes.Resource, 8)

	addFunc := func(r kubernetes.Resource) {
		addCh <- r
	}
	updateFunc := func(oldEl, newEl kubernetes.Resource) {
		updateCh <- newEl
	}
	deleteFunc := func(r kubernetes.Resource) {
		deleteCh <- r
	}

	// Blocks until the initial cache sync is complete.
	service.WatchResources(apis, addFunc, updateFunc, deleteFunc)

	select {
	case r := <-addCh:
		assert.Equal(t, existingPodName, r.Name)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for initial-sync add event")
	}

	gvr := service.gvrFromResource(kubernetes.Resource{
		Group:    "",
		Version:  "v1",
		Resource: "pods",
	})

	// Simulate add event
	_, err := service.dynamicClient.Resource(gvr).Namespace(namespace).Create(context.Background(), unstructuredPod, metav1.CreateOptions{})
	assert.NoError(t, err)

	select {
	case r := <-addCh:
		assert.Equal(t, podName, r.Name)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for add event")
	}

	// Simulate update event
	unstructuredPod.SetLabels(map[string]string{"updated": "true"})
	_, err = service.dynamicClient.Resource(gvr).Namespace(namespace).Update(context.Background(), unstructuredPod, metav1.UpdateOptions{})
	assert.NoError(t, err)

	select {
	case r := <-updateCh:
		assert.Equal(t, "true", r.Labels["updated"])
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for update event")
	}

	// Simulate delete event
	err = service.dynamicClient.Resource(gvr).Namespace(namespace).Delete(context.Background(), podName, metav1.DeleteOptions{})
	assert.NoError(t, err)

	select {
	case r := <-deleteCh:
		assert.Equal(t, podName, r.Name)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for delete event")
	}

}

func endpointsDiscovery(withEndpointSlices bool) []*metav1.APIResourceList {
	resList := []*metav1.APIResourceList{
		{
			GroupVersion: "v1",
			APIResources: []metav1.APIResource{
				{Name: "pods", Kind: "Pod", Verbs: metav1.Verbs{"list", "watch"}},
				{Name: "endpoints", Kind: "Endpoints", Verbs: metav1.Verbs{"list", "watch"}},
			},
		},
	}
	if withEndpointSlices {
		resList = append(resList, &metav1.APIResourceList{
			GroupVersion: "discovery.k8s.io/v1",
			APIResources: []metav1.APIResource{
				{Name: "endpointslices", Kind: "EndpointSlice", Verbs: metav1.Verbs{"list", "watch"}},
			},
		})
	}
	return resList
}

func discoveredNames(apis []kubernetes.ApiResource) []string {
	names := make([]string, 0, len(apis))
	for _, api := range apis {
		names = append(names, api.Name)
	}
	return names
}

func TestDiscoverApisSkipsDeprecatedEndpointsWhenEndpointSlicesServed(t *testing.T) {
	svc := newTestKubeServiceImplWithApis(endpointsDiscovery(true))

	apis, err := svc.DiscoverApis()

	assert.NoError(t, err)
	names := discoveredNames(apis)
	assert.NotContains(t, names, "endpoints")
	assert.Contains(t, names, "endpointslices")
	assert.Contains(t, names, "pods")
}

func TestDiscoverApisKeepsEndpointsWithoutEndpointSlices(t *testing.T) {
	svc := newTestKubeServiceImplWithApis(endpointsDiscovery(false))

	apis, err := svc.DiscoverApis()

	assert.NoError(t, err)
	names := discoveredNames(apis)
	assert.Contains(t, names, "endpoints")
	assert.Contains(t, names, "pods")
}

func TestDiscoverApisContinuesWhenSomeGroupsFailDiscovery(t *testing.T) {
	svc := newTestKubeServiceImplWithApis(endpointsDiscovery(true))
	svc.discoveryClient.(*mockDiscoveryClient).preferredErr = &discovery.ErrGroupDiscoveryFailed{
		Groups: map[schema.GroupVersion]error{{Group: "metrics.k8s.io", Version: "v1beta1"}: errors.New("service unavailable")},
	}

	apis, err := svc.DiscoverApis()

	assert.NoError(t, err)
	assert.Contains(t, discoveredNames(apis), "pods")
}

func TestDiscoverApisFailsOnNonPartialError(t *testing.T) {
	svc := newTestKubeServiceImplWithApis(endpointsDiscovery(true))
	svc.discoveryClient.(*mockDiscoveryClient).preferredErr = errors.New("connection refused")

	apis, err := svc.DiscoverApis()

	assert.Error(t, err)
	assert.Nil(t, apis)
}

func TestGetEventsErrorReturnsEmptyList(t *testing.T) {
	svc := newTestKubeServiceImpl()
	fakeClientset, ok := svc.clientSet.(*k8sfake.Clientset)
	if !ok {
		t.Fatalf("svc.clientSet is not a *fake.Clientset")
	}

	fakeClientset.PrependReactor("list", "events", func(action k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("some error")
	})

	events, err := svc.GetEvents(context.Background())
	assert.Error(t, err)
	assert.Empty(t, events)
}

func TestGetEventsEventsExistReturnsMapped(t *testing.T) {
	fakeKubeEvent := &corev1.Event{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "foo",
			Namespace: "bar",
		},
		InvolvedObject: corev1.ObjectReference{
			Kind:      "Pod",
			Name:      "foo-pod",
			Namespace: "bar",
		},
		Message: "test message",
		Reason:  "test reason",
		Type:    "Normal",
	}

	svc := newTestKubeServiceImpl()

	fakeClientset, ok := svc.clientSet.(*k8sfake.Clientset)
	if !ok {
		t.Fatalf("svc.clientSet is not a *fake.Clientset")
	}

	_, err := fakeClientset.CoreV1().Events("bar").Create(context.Background(), fakeKubeEvent, metav1.CreateOptions{})
	assert.NoError(t, err)

	events, err := svc.GetEvents(context.Background())

	assert.NoError(t, err)
	if assert.Len(t, events, 1) {
		assert.Equal(t, "foo-pod", events[0].Name)
		assert.Equal(t, "bar", events[0].Namespace)
		assert.Equal(t, "test message", events[0].Message)
		assert.Equal(t, "test reason", events[0].Reason)
		assert.Equal(t, "Normal", events[0].Type)
	}
}

func TestStripSecretDataRemovesPayload(t *testing.T) {
	secret := newUnstructuredResource("Secret", "v1", "s", "ns")
	secret.Object["data"] = map[string]interface{}{"k": "dg=="}
	secret.Object["stringData"] = map[string]interface{}{"k": "v"}

	out, err := stripSecretData(secret)

	assert.NoError(t, err)
	obj := out.(*unstructured.Unstructured).Object
	assert.NotContains(t, obj, "data")
	assert.NotContains(t, obj, "stringData")
	assert.Equal(t, "s", secret.GetName())
}

func TestStripSecretDataIgnoresOtherTypes(t *testing.T) {
	out, err := stripSecretData("not-unstructured")
	assert.NoError(t, err)
	assert.Equal(t, "not-unstructured", out)
}

func TestWatchResourcesCachesSecretsWithoutData(t *testing.T) {
	secret := newUnstructuredResource("Secret", "v1", "db", "ns")
	secret.Object["data"] = map[string]interface{}{"password": "c3VwZXI="}
	service := newTestKubeServiceImpl(secret)

	addCh := make(chan kubernetes.Resource, 8)
	noop := func(kubernetes.Resource) {}
	service.WatchResources(
		[]kubernetes.ApiResource{{Name: "secrets", Version: "v1", Kind: "Secret"}},
		func(r kubernetes.Resource) { addCh <- r }, func(_, _ kubernetes.Resource) {}, noop,
	)

	select {
	case r := <-addCh:
		assert.Equal(t, "db", r.Name)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for secret add event")
	}

	gvr := schema.GroupVersionResource{Version: "v1", Resource: "secrets"}
	cached := service.factory.ForResource(gvr).Informer().GetStore().List()
	require.Len(t, cached, 1)
	assert.NotContains(t, cached[0].(*unstructured.Unstructured).Object, "data")
}

func TestWatchEventsDeliversExistingAndNewEvents(t *testing.T) {
	newEvent := func(name string) *corev1.Event {
		return &corev1.Event{
			ObjectMeta:     metav1.ObjectMeta{Name: name, Namespace: "ns"},
			InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: name + "-pod", Namespace: "ns"},
			Reason:         "Started",
			Type:           "Normal",
		}
	}
	service := newTestKubeServiceImpl()
	_, err := service.clientSet.CoreV1().Events("ns").Create(context.Background(), newEvent("existing"), metav1.CreateOptions{})
	require.NoError(t, err)

	eventCh := make(chan kubernetes.Event, 8)
	service.WatchEvents(func(e *kubernetes.Event) { eventCh <- *e })
	defer close(service.informersChannels[eventsInformerKey])

	select {
	case e := <-eventCh:
		assert.Equal(t, "existing-pod", e.Name)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for existing event")
	}

	_, err = service.clientSet.CoreV1().Events("ns").Create(context.Background(), newEvent("fresh"), metav1.CreateOptions{})
	require.NoError(t, err)

	select {
	case e := <-eventCh:
		assert.Equal(t, "fresh-pod", e.Name)
		assert.Equal(t, "Started", e.Reason)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for new event")
	}

	// A second call must not start a duplicate informer.
	service.WatchEvents(func(e *kubernetes.Event) { t.Errorf("unexpected duplicate delivery: %s", e.Name) })
	time.Sleep(100 * time.Millisecond)
}

func TestWatchResources_ForbiddenTypeDoesNotBlockStartup(t *testing.T) {
	service := newTestKubeServiceImpl()
	service.dynamicClient.(*fakeDynamic.FakeDynamicClient).PrependReactor("list", "configmaps",
		func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, nil, apierrors.NewForbidden(schema.GroupResource{Resource: "configmaps"}, "", nil)
		})

	done := make(chan struct{})
	go func() {
		defer close(done)
		service.WatchResources(
			[]kubernetes.ApiResource{{Version: "v1", Name: "configmaps", Kind: "ConfigMap"}},
			func(kubernetes.Resource) {}, func(_, _ kubernetes.Resource) {}, func(kubernetes.Resource) {},
		)
	}()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("startup is waiting for a resource type Phi may not list")
	}
}
