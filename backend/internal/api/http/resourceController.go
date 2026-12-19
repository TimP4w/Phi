package controllers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	apierrors "k8s.io/apimachinery/pkg/api/errors"

	kube "github.com/timp4w/phi/internal/core/kubernetes"
	kubernetesusecases "github.com/timp4w/phi/internal/core/kubernetes/usecases"
	"github.com/timp4w/phi/internal/core/logging"
	shared "github.com/timp4w/phi/internal/core/shared"
)

type ResourceController struct {
	getResourceYAMLUseCase  shared.UseCase[kubernetesusecases.GetResourceYAMLInput, []byte]
	reconcileUseCase        shared.UseCase[kubernetesusecases.ReconcileInput, struct{}]
	suspendUseCase          shared.UseCase[kubernetesusecases.SuspendUseCaseInput, struct{}]
	resumeUseCase           shared.UseCase[kubernetesusecases.ResumeUseCaseInput, struct{}]
	getEventsUseCase        shared.UseCase[kubernetesusecases.GetEventsInput, []kube.Event]
	getTrivyFindingsUseCase shared.UseCase[kubernetesusecases.GetTrivyFindingsInput, kubernetesusecases.TrivyFindings]
}

func NewResourceController(
	getResourceYAMLUseCase shared.UseCase[kubernetesusecases.GetResourceYAMLInput, []byte],
	reconcileUseCase shared.UseCase[kubernetesusecases.ReconcileInput, struct{}],
	suspendUseCase shared.UseCase[kubernetesusecases.SuspendUseCaseInput, struct{}],
	resumeUseCase shared.UseCase[kubernetesusecases.ResumeUseCaseInput, struct{}],
	getEventsUseCase shared.UseCase[kubernetesusecases.GetEventsInput, []kube.Event],
	getTrivyFindingsUseCase shared.UseCase[kubernetesusecases.GetTrivyFindingsInput, kubernetesusecases.TrivyFindings],
) *ResourceController {
	controller := ResourceController{
		getResourceYAMLUseCase:  getResourceYAMLUseCase,
		reconcileUseCase:        reconcileUseCase,
		suspendUseCase:          suspendUseCase,
		resumeUseCase:           resumeUseCase,
		getEventsUseCase:        getEventsUseCase,
		getTrivyFindingsUseCase: getTrivyFindingsUseCase,
	}

	return &controller
}

func (rc *ResourceController) RegisterRoutes(r chi.Router) {
	r.Get("/api/resource/{id}/describe", rc.GetDescribe)
	r.Patch("/api/resource/{id}/reconcile", rc.PatchReconcile)
	r.Patch("/api/resource/{id}/suspend", rc.PatchSuspend)
	r.Patch("/api/resource/{id}/resume", rc.PatchResume)
	r.Get("/api/events", rc.GetEvents)
	r.Get("/api/trivy/findings/{id}", rc.GetTrivyFindings)
}

// DescribeResource godoc
// @Summary Get describe YAML of a resource
// @Tags resources
// @Produce plain
// @Param id path string true "UUID"
// @Success 200 {string} string
// @Failure 400 {string} string "UID is required"
// @Failure 404 {string} string "Resource not found"
// @Failure 500 {string} string "Internal server error"
// @Router /api/resource/{id}/describe [get]
func (rc *ResourceController) GetDescribe(w http.ResponseWriter, r *http.Request) {
	resourceUid := chi.URLParam(r, "id")
	if resourceUid == "" {
		http.Error(w, "Resource uid is required", http.StatusBadRequest)
		return
	}
	yamlData, err := rc.getResourceYAMLUseCase.Execute(kubernetesusecases.GetResourceYAMLInput{ResourceUid: resourceUid})
	if err != nil {
		if isNotFound(err) {
			http.Error(w, "Resource not found", http.StatusNotFound)
			return
		}
		logging.Logger().WithError(err).Error("Could not get resource YAML")
		http.Error(w, "Could not get resource", http.StatusInternalServerError)
		return
	}

	// Set content type and write response
	w.Header().Set("Content-Type", "application/x-yaml")
	w.Write(yamlData)
}

// ReconcileResource godoc
// @Summary Start the reconciliation of a resource that supports it
// @Tags resources
// @Produce json
// @Param id path string true "UUID"
// @Success 200 {string} string
// @Failure 400 {string} string "UID is required"
// @Failure 404 {string} string "Resource not found"
// @Failure 500 {string} string "Internal server error"
// @Router /api/resource/{id}/reconcile [patch]
func (rc *ResourceController) PatchReconcile(w http.ResponseWriter, r *http.Request) {
	rc.handleResourceMutation(w, r, "reconcile", func(uid string) error {
		_, err := rc.reconcileUseCase.Execute(kubernetesusecases.ReconcileInput{ResourceUid: uid})
		return err
	})
}

// SuspendResource godoc
// @Summary Suspend the reconciliation of a resource that supports it
// @Tags resources
// @Produce json
// @Param id path string true "UUID"
// @Success 200 {string} string
// @Failure 400 {string} string "UID is required"
// @Failure 404 {string} string "Resource not found"
// @Failure 500 {string} string "Internal server error"
// @Router /api/resource/{id}/suspend [patch]
func (rc *ResourceController) PatchSuspend(w http.ResponseWriter, r *http.Request) {
	rc.handleResourceMutation(w, r, "suspend", func(uid string) error {
		_, err := rc.suspendUseCase.Execute(kubernetesusecases.SuspendUseCaseInput{UID: uid})
		return err
	})
}

// ResumeResource godoc
// @Summary Resume the reconciliation of a resource that supports it
// @Tags resources
// @Produce json
// @Param id path string true "UUID"
// @Success 200 {string} string
// @Failure 400 {string} string "UID is required"
// @Failure 404 {string} string "Resource not found"
// @Failure 500 {string} string "Internal server error"
// @Router /api/resource/{id}/resume [patch]
func (rc *ResourceController) PatchResume(w http.ResponseWriter, r *http.Request) {
	rc.handleResourceMutation(w, r, "resume", func(uid string) error {
		_, err := rc.resumeUseCase.Execute(kubernetesusecases.ResumeUseCaseInput{UID: uid})
		return err
	})
}

// isNotFound covers both a miss in the store and an object deleted from the
// cluster between the store lookup and the API call.
func isNotFound(err error) bool {
	return errors.Is(err, kube.ErrNotFound) || apierrors.IsNotFound(err)
}

func (rc *ResourceController) handleResourceMutation(w http.ResponseWriter, r *http.Request, action string, execute func(string) error) {
	uid := chi.URLParam(r, "id")
	if uid == "" {
		http.Error(w, "UID is required", http.StatusBadRequest)
		return
	}

	if err := execute(uid); err != nil {
		if isNotFound(err) {
			http.Error(w, "Resource not found", http.StatusNotFound)
			return
		}
		logging.Logger().WithError(err).WithField("action", action).Error("Resource mutation failed")
		http.Error(w, "Could not mutate resource", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "success"})
}

// GetTrivyFindings godoc
// @Summary Get the parsed findings of a Trivy report
// @Tags trivy
// @Produce json
// @Param id path string true "Report UID"
// @Success 200 {object} kubernetesusecases.TrivyFindings
// @Failure 400 {string} string "UID is required"
// @Failure 404 {string} string "Report not found"
// @Failure 500 {string} string "Internal server error"
// @Router /api/trivy/findings/{id} [get]
func (rc *ResourceController) GetTrivyFindings(w http.ResponseWriter, r *http.Request) {
	reportUid := chi.URLParam(r, "id")
	if reportUid == "" {
		http.Error(w, "Report UID is required", http.StatusBadRequest)
		return
	}

	findings, err := rc.getTrivyFindingsUseCase.Execute(kubernetesusecases.GetTrivyFindingsInput{ResourceUid: reportUid})
	if err != nil {
		if errors.Is(err, kube.ErrNotFound) {
			http.Error(w, "Report not found", http.StatusNotFound)
			return
		}
		logging.Logger().WithError(err).Error("Could not get Trivy findings")
		http.Error(w, "Could not get Trivy findings", http.StatusInternalServerError)
		return
	}

	jsonFindings, err := json.Marshal(findings)
	if err != nil {
		logging.Logger().WithError(err).Error("Could not marshal Trivy findings")
		http.Error(w, "Could not marshal findings", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(jsonFindings)
}

// GetEvents godoc
// @Summary Get events
// @Tags events
// @Produce json
// @Success 200 {array} kube.Event
// @Failure 500 {string} string "Internal server error"
// @Router /api/events [get]
func (rc *ResourceController) GetEvents(w http.ResponseWriter, r *http.Request) {
	events, err := rc.getEventsUseCase.Execute(struct{}{})
	if err != nil {
		logging.Logger().WithError(err).Error("Could not get events")
		http.Error(w, "Could not get events", http.StatusInternalServerError)
		return
	}
	jsonEvents, err := json.Marshal(events)
	if err != nil {
		logging.Logger().WithError(err).Error("Could not marshal events")
		http.Error(w, "Could not marshal events", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(jsonEvents)
}
