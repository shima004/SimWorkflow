package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"text/tabwriter"

	"simworkflow/internal/experiment"
	"simworkflow/internal/workflow"
)

func runExperiment(args []string, out, errOut io.Writer) error {
	if len(args) == 0 {
		return errors.New("expected experiment validate, plan or modules")
	}
	command := args[0]
	if command == "modules" {
		return runModules(args[1:], out, errOut)
	}
	if command != "validate" && command != "plan" {
		return fmt.Errorf("unknown experiment command %q (expected validate, plan or modules)", command)
	}
	flags := flag.NewFlagSet("experiment "+command, flag.ContinueOnError)
	flags.SetOutput(errOut)
	file := flags.String("f", "", "experiment YAML file (required)")
	var format string
	if command == "plan" {
		flags.StringVar(&format, "format", "text", "output format: text or json")
	}
	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *file == "" || flags.NArg() != 0 {
		return errors.New("specify an experiment with -f FILE; positional arguments are not supported")
	}
	if command == "plan" && format != "text" && format != "json" {
		return errors.New("format must be text or json")
	}
	e, err := experiment.ReadFile(*file)
	if err != nil {
		return err
	}
	plan, err := experiment.BuildPlan(e)
	if err != nil {
		return err
	}
	if command == "validate" {
		_, err = fmt.Fprintf(out, "Experiment %s is valid: %d runs (no network requests made).\n", e.Metadata.Name, plan.TotalRuns)
		return err
	}
	if format == "json" {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		return encoder.Encode(plan)
	}
	if err := printPlan(out, plan, false); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "\nNo network requests made. No workflows submitted.")
	return err
}

func printPlan(out io.Writer, plan *experiment.Plan, summarizeResources bool) error {
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintf(w, "Experiment:\t%s\nTotal runs:\t%d\nMax parallel runs:\t%d\nTimeout per run:\t%s\n", plan.Experiment.Name, plan.TotalRuns, plan.MaxParallelRuns, plan.Timeout)
	if plan.SkipPrecompute() {
		fmt.Fprintln(w, "Precompute:\tskipped")
	}
	fmt.Fprintln(w, "\nAGENT\tCONFIGURATIONS\tRUNS")
	for _, agent := range plan.Agents {
		fmt.Fprintf(w, "%s\t%d\t%d\n", agent.Name, agent.Configurations, agent.Runs)
	}
	showResources := true
	if summarizeResources {
		requests, err := printPodRequirements(w, plan)
		if err != nil {
			return err
		}
		showResources = !printAgentResourceSummary(w, plan.Runs, requests)
	}
	fmt.Fprint(w, "\nRUN\tAGENT\tMAP\tSEED")
	if showResources {
		fmt.Fprint(w, "\tSIMULATOR CPU / MEMORY\tDEFAULT PER-ROLE CPU / MEMORY")
	}
	fmt.Fprintln(w)
	for _, run := range plan.Runs {
		fmt.Fprintf(w, "%s\t%s\t%s\t%d", run.ID, run.Configuration.Agent, run.Map.DisplayName(), run.Seed)
		if showResources {
			fmt.Fprintf(w, "\t%s / %s\t%s / %s", run.Simulator.Resources.CPU, run.Simulator.Resources.Memory, run.Configuration.Resources.CPU, run.Configuration.Resources.Memory)
		}
		fmt.Fprintln(w)
		if run.Map.Version != "" {
			fmt.Fprintf(w, "  map: %s@%s (resolved during render/submit)\n", run.Map.RegistryName(), run.Map.Version)
		}
		if p := run.Simulator.Parameters; p != nil && p.Timesteps != nil {
			fmt.Fprintf(w, "  timesteps: %d\n", *p.Timesteps)
		}
		if showResources {
			printRoleResources(w, "  ", run.Configuration)
		}
		keys := sortedModuleKeys(run.Configuration.Modules)
		for _, group := range sortedModuleKeys(run.Configuration.Groups) {
			fmt.Fprintf(w, "  group %s = %s\n", group, run.Configuration.Groups[group])
		}
		for _, key := range keys {
			fmt.Fprintf(w, "  %s = %s\n", key, run.Configuration.Modules[key])
		}
	}
	if plan.UnresolvedMaps {
		fmt.Fprintln(w, "\nRegistered map versions are unresolved; run IDs are provisional until render or submit.")
	}
	return w.Flush()
}

func printPodRequirements(w io.Writer, plan *experiment.Plan) (map[string]*workflow.PodRequests, error) {
	collector := experiment.EffectiveCollectorResources(plan.CollectorResources)
	byAgent := make(map[string]*workflow.PodRequests)
	var required workflow.PodRequests
	for _, run := range plan.Runs {
		requests, err := workflow.KnownPodRequests(run, collector)
		if err != nil {
			return nil, fmt.Errorf("run %s resources: %w", run.ID, err)
		}
		required.Include(requests)
		agent := run.Configuration.Agent
		if byAgent[agent] == nil {
			byAgent[agent] = new(workflow.PodRequests)
		}
		byAgent[agent].Include(requests)
	}
	fmt.Fprintf(w, "\nMinimum node allocatable to fit any one run Pod (CPU / memory): %s\n", required)
	return byAgent, nil
}

func printAgentResourceSummary(w io.Writer, runs []experiment.Run, requests map[string]*workflow.PodRequests) bool {
	if len(runs) == 0 {
		return false
	}
	simulator := runs[0].Simulator.Resources
	roles := experiment.Roles()
	byAgent := make(map[string]experiment.Configuration)
	var agents []string
	for _, run := range runs {
		if run.Simulator.Resources != simulator {
			return false
		}
		config := run.Configuration
		first, exists := byAgent[config.Agent]
		if !exists {
			agents = append(agents, config.Agent)
			byAgent[config.Agent] = config
			continue
		}
		for _, role := range roles {
			if config.ResourcesForRole(role) != first.ResourcesForRole(role) {
				return false
			}
		}
	}

	fmt.Fprintln(w, "\nResources (CPU / memory):")
	fmt.Fprintf(w, "  Simulator: %s / %s\n", simulator.CPU, simulator.Memory)
	for _, agent := range agents {
		fmt.Fprintf(w, "  Agent %s:\n", agent)
		printRoleResources(w, "    ", byAgent[agent])
		fmt.Fprintf(w, "    Per-stage Pod minimum: %s\n", requests[agent])
	}
	return true
}

func printRoleResources(w io.Writer, indent string, configuration experiment.Configuration) {
	for _, role := range experiment.Roles() {
		resources := configuration.ResourcesForRole(role)
		fmt.Fprintf(w, "%s%s (+ centre): %s CPU / %s\n", indent, role, resources.CPU, resources.Memory)
	}
}

func sortedModuleKeys(modules map[string]string) []string {
	// JSON output already sorts map keys. Keep human output deterministic too.
	keys := make([]string, 0, len(modules))
	for key := range modules {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
