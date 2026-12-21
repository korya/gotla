//go:build unix

package files

import (
	"os"
	"syscall"
)

// Do not follow a replacement link or wait for a writer on a swapped FIFO.
func openRegular(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
}
