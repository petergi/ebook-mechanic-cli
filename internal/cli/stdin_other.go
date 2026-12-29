//go:build !darwin && !linux

package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
)

type contextReader struct {
	ctx context.Context
	r   *os.File
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	st, err := r.r.Stat()
	if err != nil {
		return 0, err
	}
	if st.Mode().IsRegular() {
		return r.r.Read(p)
	}
	defer func() { _ = r.r.SetReadDeadline(time.Time{}) }()
	for {
		if err := r.ctx.Err(); err != nil {
			return 0, err
		}
		if err = r.r.SetReadDeadline(time.Now().Add(100 * time.Millisecond)); err != nil {
			return 0, fmt.Errorf("stdin cannot be interrupted, validate a regular file: %w", err)
		}
		n, err := r.r.Read(p)
		if n > 0 || !errors.Is(err, os.ErrDeadlineExceeded) {
			return n, err
		}
	}
}
