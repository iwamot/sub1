package atomicfile

import (
	"errors"
	"fmt"
	"io/fs"
)

// modeBits is what os.Chmod can carry over from the original file: the
// permission bits plus setuid, setgid, and sticky.
const modeBits = fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky

// modeToKeep is the part of a file's mode that its replacement is given.
func modeToKeep(mode fs.FileMode) fs.FileMode {
	return mode & modeBits
}

// bare strips the wrapping the os errors come in, which names a path of its
// own and leads with the operation that failed. What went wrong is the error
// inside all of it.
func bare(err error) error {
	for inner := errors.Unwrap(err); inner != nil; inner = errors.Unwrap(err) {
		err = inner
	}
	return err
}

// writeError words why the file cannot be written. The read has already
// succeeded by the time it is, so naming the operation tells this apart from
// a file that could not be read, which fails with the same words. Which way
// out to take is the caller's to choose, so both are named.
func writeError(err error) error {
	tail := ""
	if errors.Is(err, fs.ErrPermission) {
		tail = "; make it writable, or edit a copy"
	}
	return fmt.Errorf("cannot write the file: %w%s", bare(err), tail)
}

// createError words why no temporary file can be made in dir. The temporary
// file's name means nothing to the caller; the directory is what needs write
// permission. The file being replaced is named by the caller, which puts it
// in front of every file error alike. The way out is the directory's mode,
// not the file's, which is why it differs from the one of writeError.
func createError(dir string, err error) error {
	tail := ""
	if errors.Is(err, fs.ErrPermission) {
		tail = "; make the directory writable"
	}
	return fmt.Errorf("cannot create a temporary file in %s: %w%s", dir, bare(err), tail)
}

// replaceError words why the temporary file cannot take the file's place. A
// file that is a mount point of its own, as one bound into a container is,
// can be written but not replaced, and so can another user's file in a
// directory with the sticky bit.
func replaceError(err error) error {
	return fmt.Errorf("cannot replace the file: %w", bare(err))
}
