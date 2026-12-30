package mcp

import "testing"

func TestManualCommand(t *testing.T) {
	args := []string{"mcp", "add-json", "-s", "user", "bifrost", `{"a":"it's"}`}
	const plain = `claude mcp add-json -s user bifrost `
	for name, test := range map[string]struct{ goos, dir, current, want string }{
		"default":            {"linux", "", "", plain + `'{"a":"it'\''s"}'`},
		"directory":          {"linux", "/a b/it's", "", `CLAUDE_CONFIG_DIR='/a b/it'\''s' ` + plain + `'{"a":"it'\''s"}'`},
		"default, elsewhere": {"darwin", "", "/other", `env -u CLAUDE_CONFIG_DIR ` + plain + `'{"a":"it'\''s"}'`},
		"Windows":            {"windows", `C:\a b\it's`, "", `$env:CLAUDE_CONFIG_DIR='C:\a b\it''s'; ` + plain + `'{"a":"it''s"}'`},
		"Windows, elsewhere": {"windows", "", `C:\other`, `$env:CLAUDE_CONFIG_DIR=$null; ` + plain + `'{"a":"it''s"}'`},
	} {
		if got := manualCommand(test.goos, test.dir, test.current, args); got != test.want {
			t.Errorf("%s: %s, want %s", name, got, test.want)
		}
	}
}
