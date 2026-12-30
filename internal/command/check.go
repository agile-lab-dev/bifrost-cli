package command

import (
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"
)

// A checkOnly Runner validates a command line against the real dispatch and
// flag sets, then stops before any effect. The docs examples are checked so.
var (
	errParsed  = errors.New("flags parsed")
	errStopped = errors.New("stopped before a command that takes no flags")
)

// parse is fs.Parse for a command. A checkOnly Runner stops here, and rejects
// arguments that would leave later flags unchecked.
func (r *Runner) parse(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !r.checkOnly {
		return nil
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
	}
	var err error
	fs.Visit(func(f *flag.Flag) {
		switch value := f.Value.String(); {
		case f.Name == "auth":
			_, err = parseAuthMode(value)
		case f.Name == "format" && !slices.Contains(helperFormats, value):
			err = fmt.Errorf("unknown helper format %q", value)
		}
	})
	if err != nil {
		return err
	}
	return errParsed
}

// stop keeps a checkOnly Runner from running a command that has no flags.
func (r *Runner) stop() error {
	if r.checkOnly {
		return errStopped
	}
	return nil
}
