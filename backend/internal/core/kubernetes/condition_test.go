package kubernetes

import (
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
		{"completed pod", Condition{Type: "Ready", Status: "False", Reason: "PodCompleted"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.cond.IsFailing())
		})
	}
}
