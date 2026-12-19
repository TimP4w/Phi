package kubernetes

// negativePolarityConditions are healthy when False and failing when True.
var negativePolarityConditions = map[string]bool{
	"Stalled":            true,
	"Reconciling":        true,
	"MemoryPressure":     true,
	"DiskPressure":       true,
	"PIDPressure":        true,
	"NetworkUnavailable": true,
	"ReplicaFailure":     true,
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
