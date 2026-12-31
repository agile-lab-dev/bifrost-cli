package resolve

import (
	"testing"

	"github.com/maximhq/bifrost/cli/internal/config"
	"github.com/maximhq/bifrost/cli/internal/envvar"
)

func TestContext(t *testing.T) {
	state := &config.State{Profiles: []config.Profile{{ID: "a"}, {ID: "b"}}, LastProfileID: "b"}
	for _, test := range []struct{ name, contextName, url, want, err string }{
		{name: "current", want: "b"},
		{name: "named", contextName: "a", want: "a"},
		{name: "named with URL", contextName: "a", url: "https://x", want: "a"},
		{name: "URL only is ad hoc", url: "https://x"},
		{name: "missing", contextName: "c", err: `context "c" was not found; run 'bifrost context list'`},
	} {
		t.Run(test.name, func(t *testing.T) {
			profile, err := Context(state, test.contextName, test.url)
			got, message := "", ""
			if profile != nil {
				got = profile.ID
			}
			if err != nil {
				message = err.Error()
			}
			if got != test.want || message != test.err {
				t.Errorf("Context() = %q, %q; want %q, %q", got, message, test.want, test.err)
			}
		})
	}
}

func TestGateway(t *testing.T) {
	profile := &config.Profile{BaseURL: "https://ctx"}
	for _, test := range []struct {
		name, flag, env, file, want string
		profile                     *config.Profile
		source                      string
	}{
		{name: "flag", flag: "https://flag", env: "https://env", profile: profile, want: "https://flag", source: "--base-url"},
		{name: "environment", env: "https://env", profile: profile, want: "https://env", source: envvar.BaseURL},
		{name: "context", file: "https://file", profile: profile, want: "https://ctx"},
		{name: "config file", file: "https://file", want: "https://file"},
		{name: "unset"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv(envvar.BaseURL, test.env)
			var flag *string
			if test.flag != "" {
				flag = &test.flag
			}
			got := Gateway(flag, test.profile, func() string { return test.file })
			if got != (Value{test.want, test.source}) {
				t.Errorf("Gateway() = %+v", got)
			}
		})
	}
}

func TestModel(t *testing.T) {
	for _, test := range []struct{ name, env, context, want, source string }{
		{name: "environment", env: "p/env", context: "p/ctx", want: "p/env", source: envvar.Model},
		{name: "context", context: "p/ctx", want: "p/ctx"},
		{name: "unset"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv(envvar.Model, test.env)
			got := Model(&config.Profile{DefaultModel: test.context})
			if got != (Value{test.want, test.source}) {
				t.Errorf("Model() = %+v", got)
			}
		})
	}
}

func TestMissingContextWithoutAName(t *testing.T) {
	if got := MissingContext("").Error(); got != "no gateway context is configured" {
		t.Errorf("MissingContext() = %q", got)
	}
}
