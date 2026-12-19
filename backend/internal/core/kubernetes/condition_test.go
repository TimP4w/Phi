package kubernetes

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCondition_IsFailing(t *testing.T) {
	tests := []struct {
		name string
		cond Condition
		want bool
	}{
		{"ready", Condition{Type: "Ready", Status: "True"}, false},
		{"not ready", Condition{Type: "Ready", Status: "False"}, true},
		{"ready unknown", Condition{Type: "Ready", Status: "Unknown"}, true},
		{"no memory pressure", Condition{Type: "MemoryPressure", Status: "False"}, false},
		{"memory pressure", Condition{Type: "MemoryPressure", Status: "True"}, true},
		{"replica failure", Condition{Type: "ReplicaFailure", Status: "True"}, true},
		{"failed job", Condition{Type: "Failed", Status: "True", Reason: "BackoffLimitExceeded"}, true},
		{"running job", Condition{Type: "Suspended", Status: "False"}, false},
		{"healthy autoscaler", Condition{Type: "ScalingLimited", Status: "False", Reason: "DesiredWithinRange"}, false},
		{"completed pod", Condition{Type: "Ready", Status: "False", Reason: "PodCompleted"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.cond.IsFailing())
		})
	}
}

func TestCondition_JSONCarriesVerdict(t *testing.T) {
	out, err := json.Marshal(Condition{Type: "ReplicaFailure", Status: "True", Reason: "FailedCreate"})

	assert.NoError(t, err)
	assert.Contains(t, string(out), `"type":"ReplicaFailure"`)
	assert.Contains(t, string(out), `"failing":true`)
}
