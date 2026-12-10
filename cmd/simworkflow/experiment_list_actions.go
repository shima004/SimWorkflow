package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"simworkflow/internal/config"
)

type experimentActionPlan struct {
	details string
	runs    []string
	execute func([]string, io.Writer) error
}

type prepareExperimentAction func(operation, name string) (experimentActionPlan, error)

func experimentActions(ctx context.Context, load, loadDelete func() (config.Config, error)) prepareExperimentAction {
	return func(operation, name string) (experimentActionPlan, error) {
		loader := load
		if operation == "Delete" {
			loader = loadDelete
		}
		c, err := loader()
		if err != nil {
			return experimentActionPlan{}, err
		}
		switch operation {
		case "Delete":
			plan, err := prepareDeletion(ctx, c, name)
			if err != nil {
				return experimentActionPlan{}, err
			}
			var preview strings.Builder
			if err := plan.preview(&preview); err != nil {
				return experimentActionPlan{}, err
			}
			return experimentActionPlan{
				details: preview.String() + "Delete the live Argo Workflow, its archive entry (if present), and the S3 data above.",
				execute: func(_ []string, out io.Writer) error {
					current, err := prepareDeletion(ctx, c, name)
					if err != nil {
						return err
					}
					if !plan.sameTargets(current) {
						return errors.New("deletion targets changed; reopen the preview to confirm the current targets")
					}
					if err := current.execute(ctx, c); err != nil {
						return err
					}
					_, err = fmt.Fprintln(out, "Deleted experiment and its S3 data.")
					return err
				},
			}, nil
		case "Retry":
			source, err := loadSavedExecution(ctx, c, name)
			if err != nil {
				return experimentActionPlan{}, err
			}
			if !completedPhase(source.snapshot.Status.Phase) {
				return experimentActionPlan{}, errors.New("only completed workflows can be retried")
			}
			runs := make([]string, 0, len(source.plan.Runs))
			for _, run := range source.plan.Runs {
				runs = append(runs, run.ID)
			}
			if len(runs) == 0 {
				return experimentActionPlan{}, errors.New("the saved plan has no runs")
			}
			return experimentActionPlan{
				runs:    runs,
				details: "Submit a new Workflow using the saved plan for these run IDs:",
				execute: func(ids []string, out io.Writer) error {
					return runRetry(ctx, []string{"--run", strings.Join(ids, ","), "--", name}, c, out, out)
				},
			}, nil
		case "Download":
			if !validWorkflowName(name) {
				return experimentActionPlan{}, errors.New("invalid workflow name")
			}
			output, err := filepath.Abs(filepath.Join("artifacts", name))
			if err != nil {
				return experimentActionPlan{}, err
			}
			return experimentActionPlan{
				details: "Download all available results for the selected Workflow (all runs and stages).\nOutput directory: " + output,
				execute: func(_ []string, out io.Writer) error {
					return runDownload(ctx, []string{"--no-progress", "--output", output, "--", name}, c, out, out)
				},
			}, nil
		}
		return experimentActionPlan{}, fmt.Errorf("unknown experiment action %q", operation)
	}
}

type experimentActionStage int

const (
	actionLoading experimentActionStage = iota
	actionSelectRuns
	actionConfirm
	actionRunning
	actionResult
)

type experimentAction struct {
	operation, name string
	stage           experimentActionStage
	plan            experimentActionPlan
	checked         map[int]bool
	cursor, offset  int
	details         string
}

type experimentActionPrepared struct {
	action *experimentAction
	plan   experimentActionPlan
	err    error
}

type experimentActionFinished struct {
	action *experimentAction
	output string
	err    error
}

func (m *experimentListModel) beginAction(operation string) tea.Cmd {
	if len(m.items) == 0 || m.prepareAction == nil {
		return nil
	}
	action := &experimentAction{operation: operation, name: m.items[m.selected].Name}
	m.action = action
	prepare := m.prepareAction
	return func() tea.Msg {
		plan, err := prepare(operation, action.name)
		return experimentActionPrepared{action: action, plan: plan, err: err}
	}
}

func (m *experimentListModel) actionKey(key string) tea.Cmd {
	a := m.action
	if a.stage == actionRunning {
		return nil
	}
	switch key {
	case "esc", "q", "ctrl+c":
		m.action = nil
		return nil
	}
	if a.stage == actionSelectRuns {
		switch key {
		case "up", "k":
			a.cursor = max(0, a.cursor-1)
		case "down", "j":
			a.cursor = min(len(a.plan.runs)-1, a.cursor+1)
		case "pgup":
			a.cursor = max(0, a.cursor-m.actionRows())
		case "pgdown":
			a.cursor = min(len(a.plan.runs)-1, a.cursor+m.actionRows())
		case " ":
			if a.checked[a.cursor] {
				delete(a.checked, a.cursor)
			} else {
				a.checked[a.cursor] = true
			}
		case "enter":
			if len(a.checked) > 0 {
				a.stage, a.offset = actionConfirm, 0
				a.details = a.plan.details + "\n" + strings.Join(a.selectedIDs(), "\n")
			}
		}
		return nil
	}
	switch key {
	case "up", "k":
		a.offset = max(0, a.offset-1)
	case "down", "j":
		a.offset = min(a.offset+1, m.actionMaxOffset())
	case "pgup":
		a.offset = max(0, a.offset-m.actionRows())
	case "pgdown":
		a.offset = min(a.offset+m.actionRows(), m.actionMaxOffset())
	case "enter":
		if a.stage == actionResult {
			m.action = nil
		}
	case "y":
		if a.stage == actionConfirm && m.height >= 3 {
			a.stage, a.offset = actionRunning, 0
			ids, execute := a.selectedIDs(), a.plan.execute
			return func() tea.Msg {
				var out strings.Builder
				err := execute(ids, &out)
				return experimentActionFinished{action: a, output: out.String(), err: err}
			}
		}
	}
	return nil
}

func (a *experimentAction) selectedIDs() []string {
	ids := make([]string, 0, len(a.checked))
	for index, id := range a.plan.runs {
		if a.checked[index] {
			ids = append(ids, id)
		}
	}
	return ids
}

func (m experimentListModel) actionRows() int {
	return max(1, m.height-2)
}

func (m experimentListModel) actionDetails() []string {
	a := m.action
	details := a.details
	if ansi.StringWidth(a.operation+" | Workflow: "+experimentListCell(a.name)) > m.width {
		details = "Workflow: " + experimentListCell(a.name) + "\n" + details
	}
	return strings.Split(ansi.Hardwrap(screenText(details), m.width, true), "\n")
}

func (m experimentListModel) actionMaxOffset() int {
	return max(0, len(m.actionDetails())-m.actionRows())
}

func (m experimentListModel) actionView() string {
	a := m.action
	title := a.operation + " | Workflow: " + experimentListCell(a.name)
	lines := []string{title}
	footer := "Esc cancel"
	switch a.stage {
	case actionLoading:
		lines = append(lines, "Loading operation details…")
	case actionSelectRuns:
		footer = fmt.Sprintf("%d selected | ↑↓ move  Space toggle  Enter review  Esc cancel", len(a.checked))
		start := min(max(0, a.cursor-m.actionRows()+1), max(0, len(a.plan.runs)-m.actionRows()))
		end := min(start+m.actionRows(), len(a.plan.runs))
		for i := start; i < end; i++ {
			cursor, checked := " ", " "
			if i == a.cursor {
				cursor = ">"
			}
			if a.checked[i] {
				checked = "x"
			}
			lines = append(lines, fmt.Sprintf("%s [%s] %s", cursor, checked, experimentListCell(a.plan.runs[i])))
		}
	case actionRunning:
		lines = append(lines, "Executing…")
		footer = ""
	case actionConfirm, actionResult:
		details := m.actionDetails()
		start := min(a.offset, m.actionMaxOffset())
		end := min(start+m.actionRows(), len(details))
		lines = append(lines, details[start:end]...)
		if a.stage == actionConfirm {
			footer = "y confirm  Esc cancel"
		} else {
			footer = "Enter return"
		}
		if len(details) > m.actionRows() {
			footer += fmt.Sprintf("  ↑↓ scroll (%d–%d/%d)", start+1, end, len(details))
		}
	}
	for i := range lines {
		lines[i] = ansi.Truncate(lines[i], m.width, "…")
	}
	if m.height == 1 {
		return lines[0]
	}
	lines = append(lines[:min(len(lines), m.height-1)], ansi.Truncate(footer, m.width, "…"))
	return strings.Join(lines, "\n")
}
