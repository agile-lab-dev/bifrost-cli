//go:build !windows

package runtime

import (
	"os"
	"path/filepath"
	"syscall"
)

// ttyPath returns the device path of the terminal behind the first of files that
// has one, or /dev/tty. Key readers need the device itself: macOS cannot poll
// /dev/tty, so read deadlines fail there and an idle Read returns at once.
func ttyPath(files ...*os.File) string {
	// Linux has pseudo-terminals in /dev/pts, macOS has them in /dev.
	terminals, _ := filepath.Glob("/dev/tty*")
	pseudo, _ := filepath.Glob("/dev/pts/*")
	terminals = append(terminals, pseudo...)
	for _, file := range files {
		info, err := file.Stat()
		if err != nil {
			continue
		}
		for _, path := range terminals {
			// SameFile, not the device number: another devpts instance reuses the numbers.
			if other, err := os.Stat(path); err == nil && os.SameFile(info, other) && path != "/dev/tty" && canRead(path) {
				return path
			}
		}
	}
	return "/dev/tty"
}

// canRead reports whether path opens for reading. After su, the terminal device
// can belong to another user while /dev/tty still opens.
func canRead(path string) bool {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
	if err != nil {
		return false
	}
	_ = file.Close()
	return true
}
