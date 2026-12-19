package kubernetes_test

import (
	"fmt"
	"reflect"
	"testing"

	kube "github.com/timp4w/phi/internal/core/kubernetes"
	"pgregory.net/rapid"
)

func strMap() *rapid.Generator[map[string]string] {
	return rapid.MapOfN(
		rapid.StringMatching(`[a-z]{1,8}`),
		rapid.StringMatching(`[a-z0-9]{0,8}`),
		0, 4,
	)
}

func conditionGen() *rapid.Generator[kube.Condition] {
	return rapid.Custom(func(t *rapid.T) kube.Condition {
		return kube.Condition{
			Message: rapid.String().Draw(t, "msg"),
			Reason:  rapid.String().Draw(t, "reason"),
			Status:  rapid.SampledFrom([]string{"True", "False", "Unknown"}).Draw(t, "status"),
			Type:    rapid.StringMatching(`[A-Za-z]{1,10}`).Draw(t, "type"),
		}
	})
}

func containerGen() *rapid.Generator[kube.Container] {
	return rapid.Custom(func(t *rapid.T) kube.Container {
		return kube.Container{
			Name:         rapid.StringMatching(`[a-z]{1,8}`).Draw(t, "name"),
			Image:        rapid.StringMatching(`[a-z/:.]{1,12}`).Draw(t, "image"),
			Ready:        rapid.Bool().Draw(t, "ready"),
			RestartCount: rapid.Int32Range(0, 100).Draw(t, "restarts"),
			State:        rapid.SampledFrom([]string{"Running", "Waiting", "Terminated"}).Draw(t, "state"),
		}
	})
}

func resourceGen() *rapid.Generator[kube.Resource] {
	return rapid.Custom(func(t *rapid.T) kube.Resource {
		r := kube.Resource{
			Kind:        rapid.StringMatching(`[A-Za-z]{1,10}`).Draw(t, "kind"),
			Namespace:   rapid.StringMatching(`[a-z]{1,8}`).Draw(t, "ns"),
			Name:        rapid.StringMatching(`[a-z]{1,8}`).Draw(t, "name"),
			UID:         rapid.String().Draw(t, "uid"),
			ParentIDs:   rapid.SliceOfN(rapid.String(), 0, 4).Draw(t, "parentIDs"),
			ParentRefs:  rapid.SliceOfN(rapid.String(), 0, 4).Draw(t, "parentRefs"),
			Labels:      strMap().Draw(t, "labels"),
			Annotations: strMap().Draw(t, "annotations"),
			Conditions:  rapid.SliceOfN(conditionGen(), 0, 4).Draw(t, "conditions"),
		}
		if rapid.Bool().Draw(t, "hasPod") {
			r.PodMetadata = &kube.PodMetadata{
				Phase:      rapid.SampledFrom([]string{"Running", "Pending", "Failed"}).Draw(t, "phase"),
				Image:      rapid.StringMatching(`[a-z/:.]{1,12}`).Draw(t, "image"),
				Containers: rapid.SliceOfN(containerGen(), 0, 4).Draw(t, "containers"),
			}
		}
		if rapid.Bool().Draw(t, "hasKustomization") {
			r.KustomizationMetadata = &kube.KustomizationMetadata{
				Path: rapid.String().Draw(t, "path"),
				DependsOn: rapid.SliceOfN(rapid.Custom(func(t *rapid.T) kube.DependencyRef {
					return kube.DependencyRef{Name: rapid.String().Draw(t, "name"), Namespace: rapid.String().Draw(t, "ns")}
				}), 0, 3).Draw(t, "dependsOn"),
			}
		}
		return r
	})
}

func TestClone_EqualToOriginal(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		r := resourceGen().Draw(t, "r")
		if !reflect.DeepEqual(r, r.Clone()) {
			t.Fatal("clone is not deep-equal to the original")
		}
	})
}

func TestClone_MutationDoesNotAffectOriginal(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		r := resourceGen().Draw(t, "r")
		snapshot := deepEqualString(r)
		c := r.Clone()

		// Mutate every mutable field reachable through the clone. If any shares
		// backing storage with the original, the snapshot comparison below fails.
		for i := range c.ParentIDs {
			c.ParentIDs[i] = "mutated"
		}
		for i := range c.ParentRefs {
			c.ParentRefs[i] = "mutated"
		}
		for k := range c.Labels {
			c.Labels[k] = "mutated"
		}
		c.Labels["__added__"] = "x"
		for k := range c.Annotations {
			c.Annotations[k] = "mutated"
		}
		c.Annotations["__added__"] = "x"
		for i := range c.Conditions {
			c.Conditions[i].Message = "mutated"
		}
		if c.PodMetadata != nil {
			c.PodMetadata.Phase = "mutated"
			for i := range c.PodMetadata.Containers {
				c.PodMetadata.Containers[i].Name = "mutated"
			}
		}
		if c.KustomizationMetadata != nil {
			c.KustomizationMetadata.Path = "mutated"
			for i := range c.KustomizationMetadata.DependsOn {
				c.KustomizationMetadata.DependsOn[i].Name = "mutated"
			}
		}

		if got := deepEqualString(r); got != snapshot {
			t.Fatalf("mutating the clone changed the original:\n before: %s\n after:  %s", snapshot, got)
		}
	})
}

// deepEqualString renders every mutable field of r into a stable string, so a
// before/after comparison detects any backing storage shared with a clone.
func deepEqualString(r kube.Resource) string {
	return joinAny(r.ParentIDs) + "|" + joinAny(r.ParentRefs) + "|" +
		mapString(r.Labels) + "|" + mapString(r.Annotations) + "|" +
		conditionsString(r.Conditions) + "|" + podString(r.PodMetadata) + "|" +
		kustomizationString(r.KustomizationMetadata)
}

func joinAny(s []string) string {
	out := ""
	for _, v := range s {
		out += v + ","
	}
	return out
}

func mapString(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	// Deterministic order for a stable snapshot string.
	for i := 0; i < len(keys); i++ {
		for j := i + 1; j < len(keys); j++ {
			if keys[j] < keys[i] {
				keys[i], keys[j] = keys[j], keys[i]
			}
		}
	}
	out := ""
	for _, k := range keys {
		out += k + "=" + m[k] + ","
	}
	return out
}

func conditionsString(cs []kube.Condition) string {
	out := ""
	for _, c := range cs {
		out += c.Type + "/" + c.Message + ","
	}
	return out
}

func podString(p *kube.PodMetadata) string {
	if p == nil {
		return "<nil>"
	}
	out := p.Phase + ";"
	for _, c := range p.Containers {
		out += c.Name + ","
	}
	return out
}

func kustomizationString(k *kube.KustomizationMetadata) string {
	if k == nil {
		return "<nil>"
	}
	return k.Path + ";" + fmt.Sprint(k.DependsOn)
}
