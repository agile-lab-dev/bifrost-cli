package app

import "testing"

// AC-13: the removed fields load without an error, and their models are not used.
func TestRunIgnoresTheOldStoredModels(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example","default_model":"p/config"}`)
	f.writeFile(f.statePath(), `{"profiles":[{"id":"default","base_url":"https://gw.example"}],"last_profile_id":"default","selections":{"default":{"harness":"codex","model":"p/selection"}}}`)

	f.run()

	if got := f.configs[0].Saved.Model; got != "" {
		t.Errorf("chooser model = %q", got)
	}
}

// A pick is the context default, the value of `config set default-model`.
func TestRunSavesThePickAsTheContextDefault(t *testing.T) {
	f := newRunFixture(t, Options{})
	f.writeConfig(`{"base_url":"https://gw.example"}`)
	f.choosers = []chooserStep{pick(choice{harness: "codex", model: "p/new"})}

	f.run()

	if got := f.state().ProfileByID("default").DefaultModel; got != "p/new" {
		t.Errorf("default model = %q", got)
	}
	if got := f.configs[1].Saved.Model; got != "p/new" {
		t.Errorf("next chooser model = %q", got)
	}
}
