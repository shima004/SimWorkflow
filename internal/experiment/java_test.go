package experiment

import (
	"os"
	"strings"
	"testing"
)

func TestJavaHeapPlan(t *testing.T) {
	e := sample(t)
	a := &e.Spec.Agents[0]
	a.Runtime = ""
	a.Resources.Memory = "4Gi"
	a.ResourcesByRole = map[string]Resources{"policeForce": {CPU: "1", Memory: "513Mi"}}
	build := func() Run {
		t.Helper()
		plan, err := BuildPlan(e)
		if err != nil {
			t.Fatal(err)
		}
		return plan.Runs[0]
	}
	base := build()
	a.Java = &JavaOptions{}
	if base.Configuration.Java != nil || build().ID != base.ID {
		t.Fatal("empty Java options should preserve the original plan")
	}
	p := HeapPercentage(90)
	a.Java = &JavaOptions{MaxHeapPercentage: &p}
	explicit := build()
	if got, err := explicit.Configuration.JavaHeapMiB("fireBrigade"); err != nil || got != 3686 || explicit.ID == base.ID {
		t.Fatalf("explicit 90%% not preserved: %d %v", got, err)
	}
	p = 75
	custom := build()
	p = 100
	if custom.ID == base.ID || custom.Configuration.ID == base.Configuration.ID {
		t.Fatal("heap change missing from identities")
	}
	for role, want := range map[string]int64{"policeForce": 384, "fireBrigade": 3072} {
		if got, err := custom.Configuration.JavaHeapMiB(role); err != nil || got != want {
			t.Fatalf("%s: %d, %v", role, got, err)
		}
	}
	a.Runtime = "python"
	if err := e.Validate(); err == nil || !strings.Contains(err.Error(), ".java") {
		t.Fatal(err)
	}
	a.Java = nil
	if build().Configuration.Java != nil {
		t.Fatal("unexpected Python heap")
	}
}

func TestJavaHeapYAML(t *testing.T) {
	data, err := os.ReadFile("../../examples/experiments/module-comparison.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"-1", "0", "101", "75.5", "'80'", "true", "1", "100"} {
		input := strings.Replace(string(data), "runtime: java", "runtime: java\n      java: {maxHeapPercentage: "+value+"}", 1)
		_, err := Decode(strings.NewReader(input))
		valid := value == "1" || value == "100"
		if (err == nil) != valid || err != nil && !strings.Contains(err.Error(), "maxHeapPercentage") {
			t.Errorf("%s: %v", value, err)
		}
	}
}

func TestJavaHeapRejectsZeroMiBAfterRounding(t *testing.T) {
	e := sample(t)
	e.Spec.Agents[0].ResourcesByRole = map[string]Resources{"ambulanceTeam": {CPU: "1", Memory: "1Mi"}}
	if err := e.Validate(); err != nil {
		t.Fatal(err)
	}
	p := HeapPercentage(90)
	e.Spec.Agents[0].Java = &JavaOptions{MaxHeapPercentage: &p}
	if err := e.Validate(); err == nil || !strings.Contains(err.Error(), "ambulanceTeam") {
		t.Fatal(err)
	}
}

func TestSimulatorHeapPlan(t *testing.T) {
	e := sample(t)
	build := func() Run {
		t.Helper()
		plan, err := BuildPlan(e)
		if err != nil {
			t.Fatal(err)
		}
		return plan.Runs[0]
	}
	base := build()
	e.Spec.Simulator.Java = &JavaOptions{}
	if empty := build(); empty.ID != base.ID || empty.Simulator.Java != nil {
		t.Fatal("empty simulator options changed plan")
	}
	p := HeapPercentage(90)
	e.Spec.Simulator.Java.MaxHeapPercentage = &p
	custom := build()
	p = 75
	if custom.ID == base.ID || custom.Configuration.ID != base.Configuration.ID || *custom.Simulator.Java.MaxHeapPercentage != 90 {
		t.Fatal("incorrect simulator heap identity or plan copy")
	}
	for _, p = range []HeapPercentage{0, -1, 101} {
		if err := e.Validate(); err == nil || !strings.Contains(err.Error(), "spec.simulator.java.maxHeapPercentage") {
			t.Fatal(err)
		}
	}
	p = 100
	e.Spec.Simulator.Resources.Memory = "10Mi"
	if err := e.Validate(); err == nil || !strings.Contains(err.Error(), "misc") {
		t.Fatal(err)
	}
	e.Spec.Simulator.Resources.Memory = "6120Mi"
	heaps, err := e.Spec.Simulator.SimulatorHeaps()
	if err != nil {
		t.Fatal(err)
	}
	var sum int64
	for _, h := range heaps {
		sum += h.MiB
	}
	if sum != 6120 || heaps[0].MiB != 2048 {
		t.Fatalf("unexpected allocation %v", heaps)
	}
}
