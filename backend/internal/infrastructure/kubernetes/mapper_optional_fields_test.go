package kubernetes

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	helmv2 "github.com/fluxcd/helm-controller/api/v2"
	"github.com/fluxcd/pkg/apis/meta"

	kube "github.com/timp4w/phi/internal/core/kubernetes"
)

func TestFluxAnnotationsMatchUpstream(t *testing.T) {
	assert.Equal(t, meta.ReconcileRequestAnnotation, kube.ReconcileRequestAnnotation)
	assert.Equal(t, helmv2.ForceRequestAnnotation, kube.ForceRequestAnnotation)
}

func TestToResource_SourcesWithoutRef(t *testing.T) {
	git := newUnstructuredResource("GitRepository", "source.toolkit.fluxcd.io/v1", "repo", "flux-system")
	git.Object["spec"] = map[string]any{"url": "https://example.com/repo.git"}
	oci := newUnstructuredResource("OCIRepository", "source.toolkit.fluxcd.io/v1beta2", "repo", "flux-system")
	oci.Object["spec"] = map[string]any{"url": "oci://example.com/repo"}

	assert.Equal(t, &kube.GitRepositoryMetadata{URL: "https://example.com/repo.git"},
		NewKubeMapper().ToResource(*git, "gitrepositories").GitRepositoryMetadata)
	assert.Equal(t, &kube.OCIRepositoryMetadata{URL: "oci://example.com/repo"},
		NewKubeMapper().ToResource(*oci, "ocirepositories").OCIRepositoryMetadata)
}

func TestToResource_HelmReleaseWithChartRef(t *testing.T) {
	obj := newUnstructuredResource("HelmRelease", "helm.toolkit.fluxcd.io/v2", "app", "default")
	obj.Object["spec"] = map[string]any{
		"chartRef": map[string]any{"kind": "OCIRepository", "name": "chart", "namespace": "flux-system"},
	}

	res := NewKubeMapper().ToResource(*obj, "helmreleases")

	assert.Equal(t, kube.SourceRef{Kind: "OCIRepository", Name: "chart", Namespace: "flux-system"}, res.HelmReleaseMetadata.SourceRef)
}

func TestToResource_KeepsConditionsOfGenericAndCertificateKinds(t *testing.T) {
	for kind, apiVersion := range map[string]string{"Issuer": "cert-manager.io/v1", "Certificate": "cert-manager.io/v1"} {
		t.Run(kind, func(t *testing.T) {
			obj := newUnstructuredResource(kind, apiVersion, "x", "default")
			obj.Object["status"] = map[string]any{"conditions": []any{
				map[string]any{"type": "Ready", "status": "False", "reason": "Failed", "message": "acme rejected"},
			}}

			res := NewKubeMapper().ToResource(*obj, "x")

			assert.Equal(t, kube.StatusFailed, res.Status)
			if assert.Len(t, res.Conditions, 1) {
				assert.Equal(t, "acme rejected", res.Conditions[0].Message)
				assert.True(t, res.Conditions[0].IsFailing())
			}
		})
	}
}

func TestToEvent_TimestampFallbacks(t *testing.T) {
	created := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	first, last := created.Add(time.Minute), created.Add(time.Hour)
	meta := metav1.ObjectMeta{CreationTimestamp: metav1.NewTime(created)}

	tests := []struct {
		name        string
		event       corev1.Event
		first, last time.Time
		count       int32
	}{
		{"legacy", corev1.Event{ObjectMeta: meta, FirstTimestamp: metav1.NewTime(first), LastTimestamp: metav1.NewTime(last), Count: 3}, first, last, 3},
		{"series", corev1.Event{ObjectMeta: meta, EventTime: metav1.NewMicroTime(first), Series: &corev1.EventSeries{Count: 4, LastObservedTime: metav1.NewMicroTime(last)}}, first, last, 4},
		{"event time only", corev1.Event{ObjectMeta: meta, EventTime: metav1.NewMicroTime(first)}, first, first, 0},
		{"creation time only", corev1.Event{ObjectMeta: meta}, created, created, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NewKubeMapper().ToEvent(&tt.event)
			assert.True(t, tt.first.Equal(got.FirstObserved), got.FirstObserved)
			assert.True(t, tt.last.Equal(got.LastObserved), got.LastObserved)
			assert.Equal(t, tt.count, got.Count)
		})
	}
}

func TestToResource_KustomizationDependsOnCarriesNamespace(t *testing.T) {
	obj := newUnstructuredResource("Kustomization", "kustomize.toolkit.fluxcd.io/v1", "app", "apps")
	obj.Object["spec"] = map[string]any{"dependsOn": []any{
		map[string]any{"name": "infra", "namespace": "flux-system"},
		map[string]any{"name": "db"},
	}}

	res := NewKubeMapper().ToResource(*obj, "kustomizations")

	assert.Equal(t, []kube.DependencyRef{
		{Name: "infra", Namespace: "flux-system"},
		{Name: "db", Namespace: "apps"},
	}, res.KustomizationMetadata.DependsOn)
}
