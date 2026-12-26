package worker

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
	"simworkflow/internal/maparchive"
	"simworkflow/internal/moduleconfig"
)

func scenarioCounts(path string) ([]int, error) { return maparchive.ScenarioCounts(path) }

func prepareAgent(root string, c Config, role string) (string, error) {
	runtime := c.Run.Configuration.Runtime
	extension := "cfg"
	precompute := "precomp_data"
	if runtime == "python" {
		extension = "yaml"
		precompute = "precompute"
	}
	base := filepath.Join("/app/config", "module."+extension)
	data, err := os.ReadFile(base)
	if err != nil {
		return "", errors.New("agent image lacks its base module configuration")
	}
	rendered, err := moduleconfig.Render(data, runtime, c.Run.Configuration.Modules)
	if err != nil {
		return "", err
	}
	output := filepath.Join(root, "modules", role, "module."+extension)
	if err := os.WriteFile(output, rendered, 0644); err != nil {
		return "", err
	}
	if runtime == "python" {
		path := "/app/config/launcher.yaml"
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		var launcher map[string]any
		if yaml.Unmarshal(data, &launcher) != nil {
			return "", errors.New("invalid agent launcher YAML")
		}
		set := func(keys []string, value any) {
			node := launcher
			for _, key := range keys[:len(keys)-1] {
				next, ok := node[key].(map[string]any)
				if !ok {
					next = map[string]any{}
					node[key] = next
				}
				node = next
			}
			node[keys[len(keys)-1]] = value
		}
		set([]string{"adf", "agent", "moduleconfig", "filename"}, output)
		set([]string{"adf", "agent", "precompute", "dir_name"}, rolePrecompute(root, role))
		set([]string{"team", "name"}, c.Run.Configuration.Agent)
		if len(c.Run.Configuration.DevelopData) > 0 {
			base, err := pythonDevelopFile(launcher)
			if err != nil {
				return "", err
			}
			path := developDataPath(root, role)
			if err := writeDevelopData("/app", path, base, c.Run.Configuration.DevelopData); err != nil {
				return "", err
			}
			set([]string{"adf", "develop", "flag"}, true)
			set([]string{"adf", "develop", "filename"}, path)
		}
		encoded, err := yaml.Marshal(launcher)
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(path, encoded, 0644); err != nil {
			return "", err
		}
	} else {
		if len(c.Run.Configuration.DevelopData) > 0 {
			base, err := javaDevelopFile("/app")
			if err != nil {
				return "", err
			}
			if err := writeDevelopData("/app", developDataPath(root, role), base, c.Run.Configuration.DevelopData); err != nil {
				return "", err
			}
		}
		path := filepath.Join("/app", precompute)
		if info, err := os.Lstat(path); err == nil {
			if info.IsDir() {
				if err := os.Remove(path); err != nil {
					return "", errors.New("agent image contains nonempty precompute data; use a clean image")
				}
			} else {
				return "", errors.New("agent precompute path already exists")
			}
		}
		if !c.Run.SkipPrecompute {
			if err := os.Symlink(rolePrecompute(root, role), path); err != nil {
				return "", err
			}
		}
	}
	return output, nil
}

//go:embed java-heap.gradle
var javaHeapScript string

func heapScriptPath(root, role string) string {
	return filepath.Join(root, "modules", role, "java-heap.gradle")
}

func prepareJavaHeap(root string, c Config, role string) error {
	cfg := c.Run.Configuration
	heap, err := cfg.JavaHeapMiB(role)
	if err != nil || heap == 0 {
		return err
	}
	if err := os.WriteFile(heapScriptPath(root, role), []byte(fmt.Sprintf(javaHeapScript, heap)), 0644); err != nil {
		return err
	}
	fmt.Printf("%s: %s Java memory=%s maxHeapPercentage=%d -Xmx%dm\n", AgentActor(role), c.Stage, cfg.ResourcesForRole(role).Memory, *cfg.Java.MaxHeapPercentage, heap)
	return nil
}

func agentCommand(c Config, phase, module string, counts []int, root, role string) []string {
	counts = append([]int(nil), counts...)
	if phase == "precompute" {
		for i, n := range counts {
			if i%2 == 1 {
				counts[i] = 0
			} else if n > 0 {
				counts[i] = 1
			}
		}
	}
	if c.Run.Configuration.Runtime == "python" {
		args := []string{"python", "main.py", "--host", "localhost", "--port", "27931", "-a", strconv.Itoa(counts[4]), "-f", strconv.Itoa(counts[0]), "-p", strconv.Itoa(counts[2]), "-ac", strconv.Itoa(counts[5]), "-fs", strconv.Itoa(counts[1]), "-po", strconv.Itoa(counts[3]), "--logger-file-name", filepath.Join(root, "logs", phase, AgentActor(role)+"-internal.log"), "--logger-file-level", "INFO", "--logger-stream-level", "INFO"}
		if phase == "precompute" {
			args = append(args, "--precompute")
		}
		return args
	}
	parts := make([]string, len(counts))
	for i, n := range counts {
		parts[i] = strconv.Itoa(n)
	}
	pre := "false"
	if phase == "precompute" {
		pre = "true"
	}
	arguments := []string{"adf.impl.DefaultLoader", "-t", strings.Join(parts, ","), "-s", "localhost:27931", "-mc", module, "-pre", pre, "-tn", c.Run.Configuration.Agent}
	if len(c.Run.Configuration.DevelopData) > 0 {
		arguments = append(arguments, "-dev", "true", "-df", developDataPath(root, role))
	}
	cmd := []string{"./gradlew", "--offline", "--no-daemon"}
	if c.Run.Configuration.Java.HasMaxHeapPercentage() {
		cmd = append(cmd, "--init-script", heapScriptPath(root, role))
	}
	return append(cmd, "launch", "--args="+strings.Join(arguments, " "))
}

func runAgent(ctx context.Context, root string, c Config, role string) error {
	counts, err := scenarioCounts(filepath.Join(root, "scenario/map/scenario.xml"))
	if err != nil {
		return err
	}
	counts = countsForRole(counts, role)
	actor := AgentActor(role)
	platoons := counts[0] + counts[2] + counts[4]
	total := platoons + counts[1] + counts[3] + counts[5]
	// Roles absent from a scenario still publish their barrier states.
	if total == 0 {
		for _, phase := range []string{c.Stage} {
			if err := writeJSON(statePath(root, phase+"."+actor), State{Success: true}); err != nil {
				return err
			}
		}
		return nil
	}
	module, err := prepareAgent(root, c, role)
	if err != nil {
		return err
	}
	for _, phase := range []string{c.Stage} {
		// Centres share their platoon's container but do not precompute.
		if phase == "precompute" && platoons == 0 {
			if err := writeJSON(statePath(root, phase+"."+actor), State{Success: true}); err != nil {
				return err
			}
			continue
		}
		// A failed server must abort the wait instead of waiting for readiness.
		for {
			if _, ok := readState(root, phase+".ready"); ok {
				break
			}
			if state, _, _ := agentStates(root, ""); state.Error != "" {
				return errors.New("another agent role failed")
			}
			if state, ok := readState(root, "server"); ok && !state.Success {
				return errors.New("server failed before agent startup")
			}
			select {
			case <-ctx.Done():
				return errors.New("agent startup deadline reached")
			case <-time.After(100 * time.Millisecond):
			}
		}
		if c.Run.Configuration.Runtime != "python" {
			if err := prepareJavaHeap(root, c, role); err != nil {
				return err
			}
		}
		p, err := start(root, phase, actor, "/app", agentCommand(c, phase, module, counts, root, role), false)
		if err != nil {
			return err
		}
		ticker := time.NewTicker(100 * time.Millisecond)
		finished := false
		for !finished {
			select {
			case err := <-p.done:
				if err != nil {
					ticker.Stop()
					return fmt.Errorf("%s agent failed; inspect %s.log", phase, actor)
				}
				finished = true
			case <-ctx.Done():
				p.stop()
				ticker.Stop()
				return errors.New("agent run deadline reached")
			case <-ticker.C:
				if state, _, _ := agentStates(root, ""); state.Error != "" {
					p.stop()
					ticker.Stop()
					return errors.New("another agent role failed")
				}
				if state, ok := readState(root, "server"); ok && !state.Success {
					p.stop()
					ticker.Stop()
					return errors.New("server failed during agent execution")
				}
				if phase == "simulation" {
					if _, ok := readState(root, "simulation.server"); ok {
						select {
						case err := <-p.done:
							if err != nil {
								ticker.Stop()
								return errors.New("simulation agent failed after server completion")
							}
						case <-time.After(5 * time.Second):
							p.stop()
						}
						finished = true
					}
				}
			}
		}
		ticker.Stop()
		if phase == "precompute" {
			files, err := precomputeFilesIn(rolePrecompute(root, role))
			if err != nil {
				return err
			}
			if len(files) == 0 {
				return errors.New("precompute agent produced no data")
			}
		}
		if phase == "simulation" && platoons > 0 && !c.Run.SkipPrecompute {
			if err := verifyResumed(root, c.Run.Configuration.Runtime, counts, role); err != nil {
				return err
			}
		}
		if err := writeJSON(statePath(root, phase+"."+actor), State{Success: true}); err != nil {
			return err
		}
		fmt.Printf("%s: %s completed\n", actor, phase)
	}
	return nil
}

var pythonPlatoon = regexp.MustCompile(`Connected to kernel: (PlatoonAmbulance|PlatoonFire|PlatoonPolice) \(`)
var pythonResumed = regexp.MustCompile(`mode:\s*(1|Mode\.PRECOMPUTED|PRECOMPUTED)\)`)

func verifyResumed(root, runtime string, counts []int, role string) error {
	name := AgentActor(role) + ".log"
	if runtime == "python" {
		name = AgentActor(role) + "-internal.log"
	}
	f, err := os.Open(filepath.Join(root, "logs/simulation", name))
	if err != nil {
		return err
	}
	defer f.Close()
	expected := counts[0] + counts[2] + counts[4]
	connected := 0
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	for scanner.Scan() {
		line := scanner.Text()
		if runtime == "python" {
			var entry struct {
				Event string `json:"event"`
			}
			if json.Unmarshal(scanner.Bytes(), &entry) != nil || !pythonPlatoon.MatchString(entry.Event) {
				continue
			}
			connected++
			if !pythonResumed.MatchString(entry.Event) {
				return errors.New("Python platoon did not resume precomputed data")
			}
		} else if strings.Contains(line, "Connected -") && strings.Contains(line, ".platoon.Platoon") {
			connected++
			if !strings.Contains(line, "(PRECOMPUTED)") {
				return errors.New("Java platoon did not resume precomputed data")
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return errors.New("could not verify agent resume log")
	}
	if expected <= 0 || connected != expected {
		return errors.New("not all expected platoon agents confirmed precomputed mode")
	}
	return nil
}
