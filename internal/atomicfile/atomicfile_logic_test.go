package atomicfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
	"testing"
)

func TestModeToKeep(t *testing.T) {
	for _, tt := range []struct{ mode, want fs.FileMode }{
		{0, 0},
		{0o400, 0o400},
		{0o644, 0o644},
		{0o777, 0o777},
		{0o755 | fs.ModeSetuid, 0o755 | fs.ModeSetuid},
		{0o755 | fs.ModeSetgid, 0o755 | fs.ModeSetgid},
		{0o777 | fs.ModeSticky, 0o777 | fs.ModeSticky},
		// What kind of file it is cannot be set.
		{0o755 | fs.ModeDir, 0o755},
		{0o777 | fs.ModeSymlink, 0o777},
		{0o600 | fs.ModeDevice | fs.ModeCharDevice, 0o600},
		{0o600 | fs.ModeNamedPipe, 0o600},
		{0o644 | fs.ModeAppend | fs.ModeExclusive | fs.ModeTemporary, 0o644},
		{0o644 | fs.ModeIrregular, 0o644},
	} {
		if got := modeToKeep(tt.mode); got != tt.want {
			t.Errorf("modeToKeep(%v) = %v, want %v", tt.mode, got, tt.want)
		}
	}
}

// Errors as the os package gives them, and as it does not.
var (
	errPlain  = errors.New("open x: y")
	errOpen   = &fs.PathError{Op: "open", Path: "/d/f", Err: syscall.EACCES}
	errRofs   = &fs.PathError{Op: "open", Path: "/d/f", Err: syscall.EROFS}
	errCreate = &fs.PathError{Op: "open", Path: "/d/.sub1-1", Err: syscall.EPERM}
	errNoDir  = &fs.PathError{Op: "open", Path: "/d/.sub1-1", Err: syscall.ENOENT}
	errRename = &os.LinkError{Op: "rename", Old: "/d/.sub1-1", New: "/d/f", Err: syscall.EBUSY}
	errSticky = &os.LinkError{Op: "rename", Old: "/d/.sub1-1", New: "/d/f", Err: syscall.EPERM}
)

func TestBare(t *testing.T) {
	for _, tt := range []struct{ err, want error }{
		{nil, nil},
		{errPlain, errPlain},
		{fs.ErrPermission, fs.ErrPermission},
		{syscall.ENOSPC, syscall.ENOSPC},
		{errOpen, syscall.EACCES},
		{errRename, syscall.EBUSY},
		{os.NewSyscallError("fsync", syscall.EIO), syscall.EIO},
		{fmt.Errorf("wrapped: %w", errOpen), syscall.EACCES},
		{fmt.Errorf("wrapped: %w", errRename), syscall.EBUSY},
		{&fs.PathError{Op: "open", Path: "/d/f", Err: errPlain}, errPlain},
	} {
		if got := bare(tt.err); got != tt.want {
			t.Errorf("bare(%v) = %v, want %v", tt.err, got, tt.want)
		}
	}
}

func TestWriteError(t *testing.T) {
	for _, tt := range []struct {
		err  error
		want string
	}{
		{errOpen, "cannot write the file: permission denied; make it writable, or edit a copy"},
		{syscall.EPERM, "cannot write the file: operation not permitted; make it writable, or edit a copy"},
		{fs.ErrPermission, "cannot write the file: permission denied; make it writable, or edit a copy"},
		// The mode of the file is not what is in the way.
		{errRofs, "cannot write the file: read-only file system"},
		{&fs.PathError{Op: "open", Path: "/d/f", Err: syscall.ETXTBSY}, "cannot write the file: text file busy"},
		{errPlain, "cannot write the file: open x: y"},
	} {
		if got := writeError(tt.err); got.Error() != tt.want {
			t.Errorf("writeError(%v) = %q, want %q", tt.err, got, tt.want)
		}
	}
}

func TestCreateError(t *testing.T) {
	for _, tt := range []struct {
		dir  string
		err  error
		want string
	}{
		{"/d", errCreate, "cannot create a temporary file in /d: operation not permitted; make the directory writable"},
		{".", syscall.EACCES, "cannot create a temporary file in .: permission denied; make the directory writable"},
		{"/a dir", errNoDir, "cannot create a temporary file in /a dir: no such file or directory"},
		{"日本", syscall.ENOSPC, "cannot create a temporary file in 日本: no space left on device"},
		{"%s", errPlain, "cannot create a temporary file in %s: open x: y"},
	} {
		if got := createError(tt.dir, tt.err); got.Error() != tt.want {
			t.Errorf("createError(%q, %v) = %q, want %q", tt.dir, tt.err, got, tt.want)
		}
	}
}

func TestReplaceError(t *testing.T) {
	for _, tt := range []struct {
		err  error
		want string
	}{
		// A file that is a mount point, and another user's in a directory
		// with the sticky bit.
		{errRename, "cannot replace the file: device or resource busy"},
		{errSticky, "cannot replace the file: operation not permitted"},
		{errPlain, "cannot replace the file: open x: y"},
	} {
		if got := replaceError(tt.err); got.Error() != tt.want {
			t.Errorf("replaceError(%v) = %q, want %q", tt.err, got, tt.want)
		}
	}
}
