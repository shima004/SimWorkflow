// Package workflow builds Argo workflows from resolved experiment runs.
package workflow

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"simworkflow/internal/experiment"
	"simworkflow/internal/worker"
)

type Options struct {
	Namespace        string
	HelperImage      string
	ServiceAccount   string
	ExecutionID      string
	ResultPrefix     string
	PrecomputeBundle *worker.ConfigBundleReference
	SimulationBundle *worker.ConfigBundleReference
	Sequences        bool
}

type RunConfig struct {
	Precompute    worker.Config
	Simulation    worker.Config
	PrecomputeURL string
	SimulationURL string
}

func Build(plan *experiment.Plan, configs []RunConfig, options Options) (map[string]any, error) {
	if plan == nil || len(plan.Runs) == 0 || plan.MaxParallelRuns <= 0 {
		return nil, errors.New("workflow requires a nonempty validated plan")
	}
	if options.HelperImage == "" || options.Namespace == "" || options.ServiceAccount == "" || len(configs) != len(plan.Runs) {
		return nil, errors.New("workflow requires helper image, namespace, service account and one configuration per run")
	}
	skip := plan.SkipPrecompute()
	stages := worker.Stages(skip)
	bundled := options.PrecomputeBundle != nil || options.SimulationBundle != nil
	if options.Sequences && !bundled {
		return nil, errors.New("sequence workflows require verified stage bundles")
	}
	validBundle := func(ref *worker.ConfigBundleReference) bool {
		return ref != nil && ref.URL != "" && experiment.ValidSHA256(ref.SHA256)
	}
	if bundled && (!validBundle(options.SimulationBundle) || options.ExecutionID == "" ||
		(!skip && !validBundle(options.PrecomputeBundle)) || (skip && options.PrecomputeBundle != nil)) {
		return nil, errors.New("workflow requires bundle URLs and SHA-256 hashes for its stages and an execution identity")
	}
	tasks := []any{}
	sequenceTasks := map[string]map[string]any{}
	sequenceCounts := map[string]int{}
	templates := []any{}
	sharedTemplates := map[string]bool{}
	addShared := func(template map[string]any, prefix string) (string, error) {
		delete(template, "name")
		data, err := json.Marshal(template)
		if err != nil {
			return "", err
		}
		digest := sha256.Sum256(data)
		name := fmt.Sprintf("shared-%s-%x", prefix, digest[:16])
		if !sharedTemplates[name] {
			template["name"] = name
			templates = append(templates, template)
			sharedTemplates[name] = true
		}
		return name, nil
	}
	mounts := []any{map[string]any{"name": "work", "mountPath": "/work"}, map[string]any{"name": "tools", "mountPath": "/tools"}}
	resource := func(r experiment.Resources) map[string]any {
		q := map[string]any{"cpu": string(r.CPU), "memory": r.Memory}
		return map[string]any{"requests": q, "limits": q}
	}
	for i, run := range plan.Runs {
		pair := configs[i]
		simulation := pair.Simulation
		if run.SkipPrecompute != skip || simulation.Run.SkipPrecompute != skip || simulation.Stage != worker.Simulation ||
			simulation.PrecomputeUpload != nil || (simulation.PrecomputeDownload == nil) != skip {
			return nil, errors.New("invalid simulation configuration for the plan's precompute mode")
		}
		if simulation.TimeoutSeconds <= 0 || (!skip && simulation.TimeoutSeconds != pair.Precompute.TimeoutSeconds) {
			return nil, errors.New("stage timeouts must be equal and positive")
		}
		if !skip && (pair.Precompute.Stage != worker.Precompute || pair.Precompute.Run.SkipPrecompute ||
			pair.Precompute.PrecomputeUpload == nil || pair.Precompute.PrecomputeDownload != nil) {
			return nil, errors.New("workflow requires a scoped precompute upload configuration")
		}
		if (bundled && (pair.PrecomputeURL != "" || pair.SimulationURL != "")) ||
			(skip && pair.PrecomputeURL != "") || (!skip && (pair.PrecomputeURL == "") != (pair.SimulationURL == "")) {
			return nil, errors.New("inconsistent stage configuration URLs")
		}
		shared := bundled || pair.SimulationURL != ""
		steps := []any{}
		stageParameters := []any{}
		stageArguments := []any{}
		for _, stage := range stages {
			c, configURL := pair.Simulation, pair.SimulationURL
			if stage == worker.Precompute {
				c, configURL = pair.Precompute, pair.PrecomputeURL
			}
			stageParameters = append(stageParameters, map[string]any{"name": stage + "-url"})
			stageArguments = append(stageArguments, map[string]any{"name": stage + "-url", "value": configURL})
			if c.Run.ID != run.ID {
				return nil, errors.New("worker configuration does not match plan")
			}
			encoded, err := json.Marshal(c)
			if err != nil {
				return nil, err
			}
			env := map[string]any{"name": "SIMWORKFLOW_RUN", "value": string(encoded)}
			if configURL != "" {
				env = map[string]any{"name": "SIMWORKFLOW_RUN_URL", "value": configURL}
			}
			if shared {
				env["value"] = "{{inputs.parameters.config-url}}"
			}
			envs := []any{env}
			if bundled {
				envs = []any{
					map[string]any{"name": "SIMWORKFLOW_CONFIG_BUNDLE_URL", "value": "{{workflow.parameters." + c.Stage + "-bundle-url}}"},
					map[string]any{"name": "SIMWORKFLOW_CONFIG_BUNDLE_SHA256", "value": "{{workflow.parameters." + c.Stage + "-bundle-sha256}}"},
					map[string]any{"name": "SIMWORKFLOW_RUN_ID", "value": "{{inputs.parameters.run-id}}"},
					map[string]any{"name": "SIMWORKFLOW_STAGE", "value": c.Stage},
					map[string]any{"name": "SIMWORKFLOW_EXECUTION_ID", "value": options.ExecutionID},
				}
				if options.Sequences {
					envs[2] = map[string]any{"name": "SIMWORKFLOW_SEQUENCE", "value": "{{inputs.parameters.sequence}}"}
					envs = append(envs, map[string]any{"name": "SIMWORKFLOW_RUN_INDEX", "value": "{{inputs.parameters.run-index}}"})
				}
			}
			containers := []any{
				map[string]any{"name": "simulator", "image": run.Simulator.Image, "command": []string{"/tools/simworkflow", "worker", "server"}, "resources": resource(run.Simulator.Resources)},
				map[string]any{"name": "main", "image": options.HelperImage, "command": []string{"/tools/simworkflow", "worker", "collect"}, "env": []any{map[string]any{"name": "SIMWORKFLOW_POD_IP", "valueFrom": map[string]any{"fieldRef": map[string]any{"fieldPath": "status.podIP"}}}}, "resources": resource(experiment.EffectiveCollectorResources(plan.CollectorResources))},
			}
			for _, role := range experiment.Roles() {
				containers = append(containers, map[string]any{"name": worker.AgentActor(role), "image": run.Configuration.Image, "command": []string{"/tools/simworkflow", "worker", "agent", "--role", role}, "resources": resource(run.Configuration.ResourcesForRole(role))})
			}
			template := map[string]any{
				"name": run.ID + "-" + c.Stage, "activeDeadlineSeconds": c.TimeoutSeconds + 180,
				"initContainers": []any{map[string]any{"name": "prepare-experiment", "image": options.HelperImage, "command": []string{"/usr/local/bin/simworkflow", "worker", "prepare"}, "env": envs, "volumeMounts": mounts, "resources": resource(experiment.Resources{CPU: "0.1", Memory: "256Mi"})}},
				"containerSet":   map[string]any{"volumeMounts": mounts, "containers": containers},
			}
			// Retry simulation once without recomputing or modifying its input data.
			if c.Stage == worker.Simulation {
				template["retryStrategy"] = map[string]any{"limit": "1", "retryPolicy": "Always"}
			}
			step := map[string]any{"name": c.Stage, "template": template["name"]}
			if shared {
				parameter, value := "config-url", "{{inputs.parameters."+c.Stage+"-url}}"
				if bundled {
					parameter, value = "run-id", "{{inputs.parameters.run-id}}"
				}
				template["inputs"] = map[string]any{"parameters": []any{map[string]any{"name": parameter}}}
				parameters := []any{map[string]any{"name": parameter, "value": value}}
				if options.Sequences {
					template["inputs"] = map[string]any{"parameters": []any{map[string]any{"name": "sequence"}, map[string]any{"name": "run-index"}}}
					parameters = []any{map[string]any{"name": "sequence", "value": "{{inputs.parameters.sequence}}"}, map[string]any{"name": "run-index", "value": "{{inputs.parameters.run-index}}"}}
				}
				name, err := addShared(template, c.Stage)
				if err != nil {
					return nil, err
				}
				step["template"] = name
				step["arguments"] = map[string]any{"parameters": parameters}
			} else {
				templates = append(templates, template)
			}
			steps = append(steps, []any{step})
		}
		wrapper := map[string]any{"name": run.ID, "steps": steps}
		task := map[string]any{"name": run.ID, "template": run.ID}
		if shared {
			wrapper["inputs"] = map[string]any{"parameters": stageParameters}
			if bundled {
				wrapper["inputs"] = map[string]any{"parameters": []any{map[string]any{"name": "run-id"}}}
			}
			if options.Sequences {
				wrapper["inputs"] = map[string]any{"parameters": []any{map[string]any{"name": "sequence"}, map[string]any{"name": "run-index"}}}
			}
			name, err := addShared(wrapper, "run")
			if err != nil {
				return nil, err
			}
			task["template"] = name
			task["arguments"] = map[string]any{"parameters": stageArguments}
			if bundled {
				task["arguments"] = map[string]any{"parameters": []any{map[string]any{"name": "run-id", "value": run.ID}}}
			}
		} else {
			templates = append(templates, wrapper)
		}
		if options.Sequences {
			group := experiment.SequenceName(run)
			sequenceCounts[group]++
			if previous, ok := sequenceTasks[group]; ok {
				if previous["template"] != task["template"] {
					return nil, errors.New("sequence members have inconsistent pod settings or deadlines")
				}
				previous["withSequence"].(map[string]any)["count"] = strconv.Itoa(sequenceCounts[group])
			} else {
				task["name"] = group
				task["arguments"] = map[string]any{"parameters": []any{map[string]any{"name": "sequence", "value": group}, map[string]any{"name": "run-index", "value": "{{item}}"}}}
				task["withSequence"] = map[string]any{"start": "0", "count": "1"}
				sequenceTasks[group] = task
				tasks = append(tasks, task)
			}
		} else {
			tasks = append(tasks, task)
		}
	}
	templates = append([]any{map[string]any{"name": "experiment", "dag": map[string]any{"failFast": false, "tasks": tasks}}}, templates...)
	name := plan.Experiment.Name
	if len(name) > 48 {
		name = strings.TrimRight(name[:48], "-")
	}
	waves := (len(configs)-1)/plan.MaxParallelRuns + 1
	deadline := int64(waves) * (configs[0].Simulation.TimeoutSeconds + int64(len(stages))*180)
	spec := map[string]any{"entrypoint": "experiment", "activeDeadlineSeconds": deadline, "serviceAccountName": options.ServiceAccount, "parallelism": plan.MaxParallelRuns, "nodeSelector": map[string]string{"kubernetes.io/arch": "amd64"}, "volumes": []any{map[string]any{"name": "work", "emptyDir": map[string]any{}}, map[string]any{"name": "tools", "emptyDir": map[string]any{}}}, "templates": templates}
	// Retain completed Pods briefly for diagnosis, regardless of success or
	// failure, and keep the Workflow available to status/download/retry.
	spec["podGC"] = map[string]any{"strategy": "OnPodCompletion", "deleteDelayDuration": "10m"}
	if bundled {
		parameters := []any{}
		for _, stage := range stages {
			ref := options.SimulationBundle
			if stage == worker.Precompute {
				ref = options.PrecomputeBundle
			}
			parameters = append(parameters,
				map[string]any{"name": stage + "-bundle-url", "value": ref.URL},
				map[string]any{"name": stage + "-bundle-sha256", "value": ref.SHA256})
		}
		spec["arguments"] = map[string]any{"parameters": parameters}
	}
	annotations := map[string]string{"simworkflow.io/execution-id": options.ExecutionID, "simworkflow.io/result-prefix": options.ResultPrefix}
	if skip {
		annotations["simworkflow.io/skip-precompute"] = "true"
	}
	if options.Sequences {
		annotations["simworkflow.io/run-sequences"] = "v1"
	}
	return map[string]any{
		"apiVersion": "argoproj.io/v1alpha1", "kind": "Workflow",
		"metadata": map[string]any{"generateName": name + "-", "namespace": options.Namespace, "labels": map[string]string{"app.kubernetes.io/managed-by": "simworkflow"}, "annotations": annotations},
		"spec":     spec,
	}, nil
}
