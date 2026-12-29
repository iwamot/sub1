package atomicfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
	"testing"
)

// bare gives what went wrong, without the operation and the path an os error
// wraps it in, and leaves an error with no path as it is.
func TestBareLeavesOnlyTheCause(t *testing.T) {
	for _, cause := range []error{fs.ErrPermission, syscall.ENOSPC, errors.New("open x: y")} {
		if got := bare(cause); got != cause {
			t.Errorf("bare(%v) = %v, want it unchanged", cause, got)
		}
		for _, op := range []string{"open", "lstat", ""} {
			for _, path := range []string{"", "f.txt", "/d/.sub1-1"} {
				err := &fs.PathError{Op: op, Path: path, Err: cause}
				for _, wrapped := range []error{err, fmt.Errorf("wrapped: %w", err)} {
					if got := bare(wrapped); got != cause {
						t.Errorf("bare(%v) = %v, want %v", wrapped, got, cause)
					}
				}
			}
			// A rename names two paths.
			err := &os.LinkError{Op: op, Old: "/d/.sub1-1", New: "/d/f.txt", Err: cause}
			for _, wrapped := range []error{err, fmt.Errorf("wrapped: %w", err)} {
				if got := bare(wrapped); got != cause {
					t.Errorf("bare(%v) = %v, want %v", wrapped, got, cause)
				}
			}
		}
	}
}
