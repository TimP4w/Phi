package metrics

import (
	kube "github.com/timp4w/phi/internal/core/kubernetes"
)

// DescendantFinder resolves resources to the pods and claims below them. It
// indexes one snapshot of the store on first use, because every snapshot
// deep-copies the store. Create one per request; it is not safe for concurrent use.
type DescendantFinder struct {
	store    kube.KubeStore
	children map[string][]*kube.Resource
}

func NewDescendantFinder(store kube.KubeStore) *DescendantFinder {
	return &DescendantFinder{store: store}
}

// Pods returns the resource itself if it is a Pod, otherwise every Pod below it.
// It returns ErrNoPods rather than an empty slice, because an empty pod set fed
// into BuildPodMatcher would produce an all-matching selector.
func (f *DescendantFinder) Pods(uid string) ([]kube.Resource, error) {
	root := f.store.GetResourceByUID(uid)
	if root == nil {
		return nil, kube.ErrNotFound
	}
	if root.Kind == "Pod" {
		return []kube.Resource{*root}, nil
	}
	pods := f.descendants(uid, "Pod")
	if len(pods) == 0 {
		return nil, ErrNoPods
	}
	return pods, nil
}

// PVCs returns every PersistentVolumeClaim below the resource, possibly none.
func (f *DescendantFinder) PVCs(uid string) []kube.Resource {
	if f.store.GetResourceByUID(uid) == nil {
		return nil
	}
	return f.descendants(uid, "PersistentVolumeClaim")
}

func (f *DescendantFinder) descendants(uid, kind string) []kube.Resource {
	if f.children == nil {
		f.children = map[string][]*kube.Resource{}
		for _, r := range f.store.GetResources() {
			for _, pid := range r.ParentIDs {
				f.children[pid] = append(f.children[pid], r)
			}
		}
	}

	var found []kube.Resource
	visited := map[string]bool{uid: true}
	queue := []string{uid}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, c := range f.children[cur] {
			if visited[c.UID] {
				continue
			}
			visited[c.UID] = true
			if c.Kind == kind {
				found = append(found, *c)
			}
			queue = append(queue, c.UID)
		}
	}
	return found
}
