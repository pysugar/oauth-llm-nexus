// Package config exposes the PKM presets shipped with the gateway.
package config

import (
	_ "embed"
	"encoding/json"
)

//go:embed pkm_model_presets.json
var presetJSON []byte

// LoadPKMTasks indexes the declared uses by public alias, including alternate names.
func LoadPKMTasks() map[string][]string {
	var presets struct {
		Groups []struct {
			ID      string
			Aliases []string
			Tasks   []string
		}
	}
	if err := json.Unmarshal(presetJSON, &presets); err != nil {
		panic(err)
	}
	tasks := make(map[string][]string)
	for _, group := range presets.Groups {
		tasks[group.ID] = group.Tasks
		for _, alias := range group.Aliases {
			tasks[alias] = group.Tasks
		}
	}
	return tasks
}
