package command

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/maximhq/bifrost/cli/internal/harness"
	"github.com/maximhq/bifrost/cli/internal/testenv"
)

type siteAction struct {
	Method      string `json:"method"`
	Path        string `json:"path"`
	Command     string `json:"command"` // what to type, with placeholders
	Destructive bool   `json:"destructive,omitempty"`
}

type siteResource struct {
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Actions     []siteAction `json:"actions"`
}

type siteEntry struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// TestDocsSiteReference writes what the site's home page knows about the CLI.
func TestDocsSiteReference(t *testing.T) {
	var reference struct {
		Agents    []string       `json:"agents"` // labels
		Flags     []siteEntry    `json:"flags"`
		ExitCodes []siteEntry    `json:"exitCodes"`
		Resources []siteResource `json:"resources"`
	}
	for _, id := range harness.IDs() {
		agent, _ := harness.Get(id)
		reference.Agents = append(reference.Agents, agent.Label)
	}
	for _, flag := range helpGlobalFlags {
		reference.Flags = append(reference.Flags, siteEntry{flag.name, flag.text})
	}
	for _, exit := range helpExitCodes {
		reference.ExitCodes = append(reference.ExitCodes, siteEntry{strconv.Itoa(exit.code), exit.text})
	}
	for _, name := range slices.Sorted(maps.Keys(resourceRegistry)) {
		descriptor := resourceRegistry[name]
		resource := siteResource{Name: name, Description: descriptor.Description}
		for _, action := range slices.Sorted(maps.Keys(descriptor.Actions)) {
			spec := descriptor.Actions[action]
			resource.Actions = append(resource.Actions, siteAction{spec.Method, spec.Path, siteCommand(name, action, spec), spec.Destructive})
		}
		reference.Resources = append(reference.Resources, resource)
	}
	body, err := json.MarshalIndent(reference, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	testenv.CheckGeneratedFile(t, "../../website/src/data/reference.json", append(body, '\n'), *updateGolden)
}

// siteCommand is an action as typed. Two actions take flags of their own.
func siteCommand(resource, action string, spec resourceAction) string {
	words := []string{"bifrost", resource, action}
	if arguments := formatArguments(spec.Arguments); arguments != "" {
		words = append(words, arguments)
	}
	switch {
	case resource == "credentials" && action == "create":
		words = append(words, "--name <name> --value-stdin")
	case resource == "virtual-keys" && action == "generate":
		words = append(words, "--name <name>")
	case spec.NeedsBody:
		words = append(words, "--body '<json>'")
	}
	return strings.Join(words, " ")
}
