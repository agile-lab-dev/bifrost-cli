package mcp

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func userCalls(calls *[]string) Run {
	return func(cmd *exec.Cmd) ([]byte, error) {
		*calls = append(*calls, strings.Join(cmd.Args[1:], " "))
		return nil, nil
	}
}

func TestUserServer(t *testing.T) {
	want := Server{Type: "http", URL: gateway + "/mcp", HeadersHelper: "helper new"}
	old := Server{Type: "http", URL: gateway + "/mcp", HeadersHelper: "helper old"}
	saved := func(entry string) string { return `{"mcpServers":{"bifrost":` + entry + `}}` }
	const (
		add    = `mcp add-json -s user bifrost {"type":"http","url":"https://gw.example/mcp","headersHelper":"helper new"}`
		remove = "mcp remove -s user bifrost"
	)
	oldEntry := saved(`{"url":"https://gw.example/mcp","headersHelper":"helper old","type":"http"}`)
	newEntry := saved(`{"type":"http","url":"https://gw.example/mcp","headersHelper":"helper new"}`)
	theirs := saved(`{"type":"http","url":"https://gw.example/mcp","headersHelper":"helper old","timeout":1}`)

	for name, test := range map[string]struct {
		config string
		calls  []string
		err    error
	}{
		"absent":        {`{"projects":{}}`, []string{add}, nil},
		"no file":       {"", []string{add}, nil},
		"the same":      {newEntry, nil, nil},
		"ours, older":   {oldEntry, []string{remove, add}, nil},
		"the user's":    {theirs, nil, ErrNotOurs},
		"a user's null": {saved(`null`), nil, ErrNotOurs},
	} {
		t.Run("add/"+name, func(t *testing.T) {
			config(t, test.config)
			var calls []string
			err := AddUser(context.Background(), userCalls(&calls), want, []Server{old})
			if !errors.Is(err, test.err) || !slices.Equal(calls, test.calls) {
				t.Errorf("AddUser ran %q with %v, want %q with %v", calls, err, test.calls, test.err)
			}
		})
	}
	for name, test := range map[string]struct {
		config string
		calls  []string
		err    error
	}{
		"ours":       {oldEntry, []string{remove}, nil},
		"absent":     {"", nil, nil},
		"the user's": {theirs, nil, ErrNotOurs},
	} {
		t.Run("remove/"+name, func(t *testing.T) {
			config(t, test.config)
			var calls []string
			err := RemoveUser(context.Background(), userCalls(&calls), old)
			if !errors.Is(err, test.err) || !slices.Equal(calls, test.calls) {
				t.Errorf("RemoveUser ran %q with %v, want %q with %v", calls, err, test.calls, test.err)
			}
		})
	}
	t.Run("unreadable configuration", func(t *testing.T) {
		config(t, "{")
		var calls []string
		if err := AddUser(context.Background(), userCalls(&calls), want, nil); err == nil || len(calls) > 0 {
			t.Errorf("AddUser ran %q with %v", calls, err)
		}
	})
}
