package kubernetes

import "context"

type FluxService interface {
	// Reconcile reconciles a FluxCD resource by patching it with a reconcile request annotation.
	Reconcile(ctx context.Context, el Resource) (*Resource, error)
	// Suspend suspends a FluxCD resource by patching it with a suspend annotation.
	Suspend(ctx context.Context, el Resource) (*Resource, error)
	// Resume resumes a suspended FluxCD resource by patching it with the suspend field set to false.
	Resume(ctx context.Context, el Resource) (*Resource, error)
}
