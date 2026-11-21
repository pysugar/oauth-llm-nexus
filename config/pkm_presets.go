// Package config exposes the PKM presets shipped with the gateway.
package config

import (
	_ "embed"
	"encoding/json"
)

//go:embed pkm_model_presets.json
var presetJSON []byte

// PKMAssignment describes the workflow that a public alias is configured to serve.
type PKMAssignment struct {
	Alias     string   `json:"alias"`
	Tasks     []string `json:"tasks,omitempty"`
	Selection string   `json:"selection,omitempty"`
}

// LoadPKMAssignments indexes preset workflow choices by the exact public alias.
func LoadPKMAssignments() map[string]PKMAssignment {
	var presets struct {
		Groups []struct {
			ID        string
			Aliases   []string
			Tasks     []string
			Selection string
		}
	}
	if err := json.Unmarshal(presetJSON, &presets); err != nil {
		panic(err)
	}
	assignments := make(map[string]PKMAssignment)
	for _, group := range presets.Groups {
		for _, alias := range append([]string{group.ID}, group.Aliases...) {
			assignments[alias] = PKMAssignment{Alias: alias, Tasks: group.Tasks, Selection: group.Selection}
		}
	}
	return assignments
}

// LoadPKMTasks returns just the workflow tasks for callers that do not need selection policies.
func LoadPKMTasks() map[string][]string {
	tasks := make(map[string][]string)
	for alias, assignment := range LoadPKMAssignments() {
		tasks[alias] = assignment.Tasks
	}
	return tasks
}
