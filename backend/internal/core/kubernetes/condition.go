package kubernetes

import "encoding/json"

// negativePolarityConditions are healthy when False and failing when True.
var negativePolarityConditions = map[string]bool{
	"Stalled":            true,
	"Reconciling":        true,
	"MemoryPressure":     true,
	"DiskPressure":       true,
	"PIDPressure":        true,
	"NetworkUnavailable": true,
	"ReplicaFailure":     true,
	"Unhealthy":          true,
	"Failed":             true, // Job
	"FailureTarget":      true, // Job
	"Suspended":          true, // Job
	"ScalingLimited":     true, // HorizontalPodAutoscaler
}

func (c Condition) IsFailing() bool {
	if negativePolarityConditions[c.Type] {
		return c.Status == "True"
	}
	// A pod that ran to completion reports Ready=False with this reason.
	if c.Reason == "PodCompleted" {
		return false
	}
	return c.Status != "True"
}

// MarshalJSON includes the verdict, so clients need no polarity rules of their own.
func (c Condition) MarshalJSON() ([]byte, error) {
	type alias Condition
	return json.Marshal(struct {
		alias
		Failing bool `json:"failing"`
	}{alias(c), c.IsFailing()})
}
