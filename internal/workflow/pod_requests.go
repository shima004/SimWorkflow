package workflow

import (
	"fmt"
	"math/big"

	"simworkflow/internal/experiment"
)

var prepareExperimentResources = experiment.Resources{CPU: "0.1", Memory: "256Mi"}

// PodRequests contains the CPU and memory declared by SimWorkflow for one
// stage Pod. Both stages use the same requests.
type PodRequests struct {
	MilliCPU  big.Int
	MemoryMiB int64
}

func (p PodRequests) String() string {
	return fmt.Sprintf("%sm / %dMi", p.MilliCPU.String(), p.MemoryMiB)
}

// Include keeps the smallest CPU and memory budget that covers either Pod.
func (p *PodRequests) Include(other PodRequests) {
	if p.MilliCPU.Cmp(&other.MilliCPU) < 0 {
		p.MilliCPU.Set(&other.MilliCPU)
	}
	p.MemoryMiB = max(p.MemoryMiB, other.MemoryMiB)
}

func KnownPodRequests(run experiment.Run, collector experiment.Resources) (PodRequests, error) {
	app := []experiment.Resources{run.Simulator.Resources, collector}
	for _, role := range experiment.Roles() {
		app = append(app, run.Configuration.ResourcesForRole(role))
	}
	var requests PodRequests
	for _, container := range app {
		if err := requests.add(container); err != nil {
			return PodRequests{}, err
		}
	}
	// The ordinary init container runs before the application containers.
	var init PodRequests
	if err := init.add(prepareExperimentResources); err != nil {
		return PodRequests{}, err
	}
	requests.Include(init)
	return requests, nil
}

func (p *PodRequests) add(container experiment.Resources) error {
	cpu, err := container.CPU.MilliCores()
	if err != nil {
		return err
	}
	memory, err := container.MemoryBytes()
	if err != nil {
		return err
	}
	p.MilliCPU.Add(&p.MilliCPU, big.NewInt(cpu))
	// Experiment memory quantities are multiples of MiB.
	p.MemoryMiB += memory >> 20
	return nil
}
