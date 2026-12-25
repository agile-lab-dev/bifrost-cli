//go:build windows

package app

import (
	"fmt"
	"os"
)

// reexecSelf on Windows cannot replace the running process (syscall.Exec is a
// stub that returns EWINDOWS). Instead, inform the user to restart manually.
func reexecSelf(_ string, _ []string, _ []string) error {
	fmt.Fprintln(os.Stdout, "Updated successfully. Please restart bifrost.")
	return nil
}
