//go:build darwin || linux

package cli

import (
	"context"
	"errors"
	"golang.org/x/sys/unix"
	"os"
)

type contextReader struct {
	ctx context.Context
	r   *os.File
}

// Wait for readiness before reading inherited descriptors, which may be blocking.
func (r contextReader) Read(p []byte) (int, error) {
	fds := []unix.PollFd{{Fd: int32(r.r.Fd()), Events: unix.POLLIN}}
	for {
		if err := r.ctx.Err(); err != nil {
			return 0, err
		}
		n, err := unix.Poll(fds, 50)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return 0, err
		}
		if n > 0 {
			return r.r.Read(p)
		}
	}
}
