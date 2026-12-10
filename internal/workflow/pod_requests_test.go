package workflow

import (
	"testing"

	"simworkflow/internal/experiment"
)

func TestKnownPodRequestsUsesLargerRequestForEachResource(t *testing.T) {
	resources := experiment.Resources{CPU: "0.001", Memory: "64Mi"}
	run := experiment.Run{
		Simulator:     experiment.Container{Resources: resources},
		Configuration: experiment.Configuration{Resources: resources},
	}
	got, err := KnownPodRequests(run, resources)
	if err != nil {
		t.Fatal(err)
	}
	// Init dominates CPU, while the five application containers dominate memory.
	if got.String() != "100m / 320Mi" {
		t.Fatalf("unexpected Pod requests: %s", got)
	}
}
