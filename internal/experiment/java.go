package experiment

import (
	"fmt"

	"go.yaml.in/yaml/v3"
)

type JavaOptions struct {
	MaxHeapPercentage *HeapPercentage `yaml:"maxHeapPercentage,omitempty" json:"maxHeapPercentage,omitempty"`
}

type HeapPercentage int

// yaml.v3 otherwise silently truncates fractional numbers decoded into integers.
func (p *HeapPercentage) UnmarshalYAML(n *yaml.Node) error {
	if n.Tag != "!!int" {
		return fmt.Errorf("line %d: java.maxHeapPercentage must be an integer", n.Line)
	}
	return n.Decode((*int)(p))
}

func (j *JavaOptions) HasMaxHeapPercentage() bool {
	return j != nil && j.MaxHeapPercentage != nil
}

// Copy explicit values into the plan, treating java: {} like an omitted field.
func (j *JavaOptions) forPlan() *JavaOptions {
	if !j.HasMaxHeapPercentage() {
		return nil
	}
	p := *j.MaxHeapPercentage
	return &JavaOptions{MaxHeapPercentage: &p}
}

// Keep the percentage denominator until after distributing the budget.
// Converting to MiB first leaves room for both the percentage and the weights.
func (j *JavaOptions) heapMiB(resources Resources, name string, weight, total int64) (int64, error) {
	if !j.HasMaxHeapPercentage() {
		return 0, nil
	}
	p := *j.MaxHeapPercentage
	if p < 1 || p > 100 {
		return 0, fmt.Errorf("java.maxHeapPercentage must be between 1 and 100")
	}
	size, err := resources.MemoryBytes()
	if err != nil {
		return 0, err
	}
	heap := (size >> 20) * int64(p) * weight / (100 * total)
	if heap == 0 {
		return 0, fmt.Errorf("java.maxHeapPercentage gives less than 1 MiB for %s", name)
	}
	return heap, nil
}

// JavaHeapMiB returns zero when the image's JVM settings should be preserved.
func (c Configuration) JavaHeapMiB(role string) (int64, error) {
	return c.Java.heapMiB(c.ResourcesForRole(role), role, 1, 1)
}

type ProcessHeap struct {
	Name string
	MiB  int64
}

// SimulatorHeaps scales the headless RCRS v1.0.4 ProcessSpec defaults.
// Precompute uses the same kernel share even though the other JVMs are absent.
func (c Container) SimulatorHeaps() ([]ProcessHeap, error) {
	if !c.Java.HasMaxHeapPercentage() {
		return nil, nil
	}
	heaps := []ProcessHeap{
		{"kernel", 2048}, {"misc", 512}, {"traffic", 1024},
		{"collapse", 512}, {"clear", 512}, {"civilian", 1512},
	}
	var total int64
	for _, h := range heaps {
		total += h.MiB
	}
	for i, h := range heaps {
		size, err := c.Java.heapMiB(c.Resources, h.Name, h.MiB, total)
		if err != nil {
			return nil, err
		}
		heaps[i].MiB = size
	}
	return heaps, nil
}
