package main

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"simworkflow/internal/argo"
)

func experimentPageKey(m experimentListModel, key tea.KeyType) experimentListModel {
	next, _ := m.Update(tea.KeyMsg{Type: key})
	return next.(experimentListModel)
}

func TestExperimentListPagesFollowTerminalHeight(t *testing.T) {
	items := make([]argo.Overview, 60)
	for i := range items {
		items[i] = argo.Overview{Name: fmt.Sprintf("experiment-%03d", i), Phase: "Succeeded"}
	}
	m := newExperimentListModel(items)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 12})
	m = next.(experimentListModel)
	if m.pager.PerPage != 9 || m.pager.TotalPages != 7 {
		t.Fatal(m.pager)
	}
	first := m.View()
	if len(strings.Split(first, "\n")) != 12 || !strings.Contains(first, "experiment-008") || strings.Contains(first, "experiment-009") {
		t.Fatal(first)
	}
	m = experimentPageKey(m, tea.KeyPgDown)
	if view := m.View(); !strings.Contains(view, "Page 2/7") || !strings.Contains(view, "experiment-009") || strings.Contains(view, "experiment-008") {
		t.Fatal(view)
	}
	next, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 8})
	m = next.(experimentListModel)
	start, end := m.pager.GetSliceBounds(len(items))
	if m.pager.PerPage != 5 || start > 9 || end <= 9 || len(strings.Split(m.View(), "\n")) > 8 {
		t.Fatal(m.pager, m.View())
	}
	m = experimentPageKey(m, tea.KeyEnd)
	m = experimentPageKey(m, tea.KeyRight)
	if view := m.View(); !strings.Contains(view, "experiment-059") || !strings.Contains(view, "Page 12/12") {
		t.Fatal(view)
	}
	m = experimentPageKey(m, tea.KeyHome)
	m = experimentPageKey(m, tea.KeyPgUp)
	if m.pager.Page != 0 {
		t.Fatal("paged before first page")
	}
	_, quit := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if quit == nil {
		t.Fatal("quit key did not exit")
	}
}

func TestExperimentListDoesNotWrapOrRenderRemoteControlCharacters(t *testing.T) {
	m := newExperimentListModel([]argo.Overview{{Name: "map\n\x1b[31m" + strings.Repeat("日本語", 50), Phase: "Running"}})
	for _, height := range []int{1, 2, 3, 4, 5, 24} {
		m.resize(20, height)
		view := m.View()
		if strings.Contains(view, "\x1b") || len(strings.Split(view, "\n")) > height {
			t.Fatal(height, view)
		}
		for _, line := range strings.Split(view, "\n") {
			if ansi.StringWidth(line) > 20 {
				t.Fatal("line wraps", line)
			}
		}
	}
}

func TestExperimentListSelectsAcrossPagesAndOpensSelectedWorkflow(t *testing.T) {
	items := make([]argo.Overview, 14)
	for i := range items {
		items[i] = argo.Overview{Name: fmt.Sprintf("workflow-%02d", i)}
	}
	m := newExperimentListModel(items)
	m.resize(160, 8)
	for range 5 {
		m = experimentPageKey(m, tea.KeyDown)
	}
	if m.selected != 5 || m.pager.Page != 1 || !strings.Contains(m.View(), "> workflow-05") {
		t.Fatal(m.View())
	}
	m = experimentPageKey(m, tea.KeyPgDown)
	if m.selected != 10 || m.pager.Page != 2 {
		t.Fatal(m.selected, m.pager)
	}
	m = experimentPageKey(m, tea.KeyUp)
	if m.selected != 9 || m.pager.Page != 1 {
		t.Fatal(m.selected, m.pager)
	}
	m.resize(160, 12)
	if m.selected != 9 || m.pager.Page != 1 {
		t.Fatal("resize lost selection", m.selected, m.pager)
	}
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	opened := next.(experimentListModel)
	if cmd == nil || opened.openName != "workflow-09" {
		t.Fatal("enter did not open selected workflow", opened.openName)
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("list input must stop before starting watch")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if next.(experimentListModel).openName != "" {
		t.Fatal("exit opened a workflow")
	}
	empty := newExperimentListModel(nil)
	next, cmd = empty.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || next.(experimentListModel).openName != "" {
		t.Fatal("empty list opened a workflow")
	}
}

func actionTestKey(t *testing.T, m experimentListModel, key tea.KeyMsg, wantCommand bool) (experimentListModel, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(key)
	if (cmd != nil) != wantCommand {
		t.Fatalf("unexpected command for %q in screen:\n%s", key.String(), m.View())
	}
	return next.(experimentListModel), cmd
}

func TestExperimentListActionsConfirmCancelAndReport(t *testing.T) {
	for _, tc := range []struct {
		key                rune
		operation, details string
		fail               bool
	}{
		{'d', "Delete", "Argo and s3://results/experiment/", false},
		{'w', "Download", "All runs to /tmp/artifacts/selected", true},
		{'r', "Retry", "Submit selected runs", false},
	} {
		t.Run(tc.operation, func(t *testing.T) {
			m := newExperimentListModel([]argo.Overview{{Name: "other"}, {Name: "selected"}})
			m.moveSelection(1)
			calls := 0
			m.prepareAction = func(operation, name string) (experimentActionPlan, error) {
				if operation != tc.operation || name != "selected" {
					t.Fatalf("preparing %s of %s", operation, name)
				}
				plan := experimentActionPlan{details: tc.details, execute: func(ids []string, out io.Writer) error {
					calls++
					if tc.key == 'r' && !slices.Equal(ids, []string{"run-b", "run-d"}) {
						t.Fatalf("submitted IDs: %v", ids)
					}
					fmt.Fprintln(out, "operation output")
					if tc.fail {
						return errors.New("remote action failed")
					}
					return nil
				}}
				if tc.key == 'r' {
					plan.runs = []string{"run-a", "run-b", "run-c", "run-d"}
				}
				return plan, nil
			}
			begin := func(m experimentListModel) experimentListModel {
				next, cmd := actionTestKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{tc.key}}, true)
				updated, _ := next.Update(cmd())
				next = updated.(experimentListModel)
				if tc.key == 'r' {
					next, _ = actionTestKey(t, next, tea.KeyMsg{Type: tea.KeyEnter}, false)
					if next.action.stage != actionSelectRuns {
						t.Fatal("empty selection advanced")
					}
					for _, key := range []tea.KeyType{tea.KeyDown, tea.KeySpace, tea.KeyDown, tea.KeyDown, tea.KeySpace, tea.KeyEnter} {
						next, _ = actionTestKey(t, next, tea.KeyMsg{Type: key}, false)
					}
					view := next.View()
					for _, id := range []string{"run-a", "run-b", "run-c", "run-d"} {
						if strings.Contains(view, id) != (id == "run-b" || id == "run-d") {
							t.Fatal(view)
						}
					}
				}
				for _, want := range []string{tc.operation, "Workflow: selected", tc.details, "y confirm"} {
					if !strings.Contains(next.View(), want) {
						t.Fatal(next.View())
					}
				}
				next, _ = actionTestKey(t, next, tea.KeyMsg{Type: tea.KeyEnter}, false)
				return next
			}
			m = begin(m)
			m, _ = actionTestKey(t, m, tea.KeyMsg{Type: tea.KeyEsc}, false)
			if calls != 0 || m.action != nil || m.selected != 1 || len(m.items) != 2 {
				t.Fatal("cancel changed the list or executed the action")
			}
			m = begin(m)
			yes := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}}
			m, execute := actionTestKey(t, m, yes, true)
			m, _ = actionTestKey(t, m, yes, false)
			next, _ := m.Update(execute())
			m = next.(experimentListModel)
			if calls != 1 || !strings.Contains(m.View(), "operation output") {
				t.Fatal(m.View(), calls)
			}
			wantResult := "Completed."
			if tc.fail {
				wantResult = "Failed: remote action failed"
			}
			if !strings.Contains(m.View(), wantResult) {
				t.Fatal(m.View())
			}
			m, _ = actionTestKey(t, m, tea.KeyMsg{Type: tea.KeyEnter}, false)
			wantItems := 2
			if tc.key == 'd' {
				wantItems = 1
			}
			if m.action != nil || len(m.items) != wantItems {
				t.Fatal(m.View())
			}
		})
	}
}

func TestExperimentListIgnoresCancelledPreparation(t *testing.T) {
	m := newExperimentListModel([]argo.Overview{{Name: "selected"}})
	m.prepareAction = func(_, _ string) (experimentActionPlan, error) {
		return experimentActionPlan{}, errors.New("load failed")
	}
	key := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}}
	m, stale := actionTestKey(t, m, key, true)
	m, _ = actionTestKey(t, m, tea.KeyMsg{Type: tea.KeyEsc}, false)
	m, current := actionTestKey(t, m, key, true)
	next, _ := m.Update(stale())
	m = next.(experimentListModel)
	if m.action.stage != actionLoading {
		t.Fatal("processed an abandoned preparation")
	}
	next, _ = m.Update(current())
	if view := next.View(); !strings.Contains(view, "Failed: load failed") {
		t.Fatal(view)
	}
}
