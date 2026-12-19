package kubernetes_test

import (
	"strings"
	"testing"

	kube "github.com/timp4w/phi/internal/core/kubernetes"
	"pgregory.net/rapid"
)

// segment generates a non-empty token free of the separators ("/" and ":")
// that the ref grammar reserves, so a generated ref never produces ambiguous
// boundaries.
func segment() *rapid.Generator[string] {
	return rapid.StringMatching(`[a-zA-Z0-9.-]{1,12}`)
}

func TestSplitAPIVersion_RoundTrips(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		group := segment().Draw(t, "group")
		version := segment().Draw(t, "version")

		g, v := kube.SplitAPIVersion(group + "/" + version)
		if g != group || v != version {
			t.Fatalf("split(%q/%q) = (%q, %q)", group, version, g, v)
		}
	})
}

func TestSplitAPIVersion_BareVersionIsCore(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// A bare version carries no "/" and must default to the core group.
		version := rapid.StringMatching(`[a-zA-Z0-9.-]{1,12}`).Draw(t, "version")
		g, v := kube.SplitAPIVersion(version)
		if g != "core" || v != version {
			t.Fatalf("split(%q) = (%q, %q), want (core, %q)", version, g, v, version)
		}
	})
}

func TestSplitAPIVersion_KeepsLastSegmentAsVersion(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// With multiple slashes only the final segment is the version; everything
		// before the last "/" is the group.
		parts := rapid.SliceOfN(segment(), 2, 5).Draw(t, "parts")
		s := strings.Join(parts, "/")

		g, v := kube.SplitAPIVersion(s)
		wantVersion := parts[len(parts)-1]
		wantGroup := strings.Join(parts[:len(parts)-1], "/")
		if g != wantGroup || v != wantVersion {
			t.Fatalf("split(%q) = (%q, %q), want (%q, %q)", s, g, v, wantGroup, wantVersion)
		}
	})
}

func TestResourceRef_StringIsDeterministic(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		ref := kube.ResourceRef{
			Group:     segment().Draw(t, "group"),
			Version:   segment().Draw(t, "version"),
			Kind:      segment().Draw(t, "kind"),
			Namespace: segment().Draw(t, "namespace"),
			Name:      segment().Draw(t, "name"),
		}
		if ref.String() != ref.String() {
			t.Fatal("String() is not deterministic")
		}
	})
}

func TestResourceRef_EmptyGroupRendersAsCore(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		ref := kube.ResourceRef{
			Group:     "",
			Version:   segment().Draw(t, "version"),
			Kind:      segment().Draw(t, "kind"),
			Namespace: segment().Draw(t, "namespace"),
			Name:      segment().Draw(t, "name"),
		}
		if got := ref.String(); !strings.HasPrefix(got, "core/") {
			t.Fatalf("String() = %q, want a core/ prefix for an empty group", got)
		}
	})
}

func TestNewRefFromAPIVersion_StringMatchesComponents(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		group := segment().Draw(t, "group")
		version := segment().Draw(t, "version")
		kind := segment().Draw(t, "kind")
		namespace := segment().Draw(t, "namespace")
		name := segment().Draw(t, "name")

		ref := kube.NewRefFromAPIVersion(name, namespace, kind, group+"/"+version)
		want := group + "/" + version + "/" + kind + ":" + namespace + "/" + name
		if got := ref.String(); got != want {
			t.Fatalf("String() = %q, want %q", got, want)
		}
	})
}
