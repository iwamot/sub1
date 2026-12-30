// Package atomicfile replaces a file's contents without leaving a partially
// written file behind if the write is interrupted.
package atomicfile

import (
	"io/fs"
	"os"
	"path/filepath"
)

// WriteFile writes data to path by way of a temporary file in the same
// directory, then renames it into place. Either the old contents or the new
// contents are visible at path; never a mix. The file's mode is preserved.
// If path is a symlink, the target is replaced, not the link. A file the
// caller cannot open for writing is left untouched.
func WriteFile(path string, data []byte) error {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(real)
	if err != nil {
		return err
	}
	if err := checkWritable(real); err != nil {
		return writeError(err)
	}
	dir := filepath.Dir(real)
	if err := replace(real, dir, data, modeToKeep(info.Mode())); err != nil {
		return err
	}
	syncDir(dir)
	return nil
}

// checkWritable asks the OS for write access to the file itself. Rename only
// needs write permission on the directory, so a read-only file would
// otherwise be replaced without complaint.
func checkWritable(path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	// Nothing was written, so there is nothing a close could fail to keep.
	defer f.Close()
	return nil
}

// replace puts a new file with data and mode, made in dir, in the place of
// the one at path, which is in dir too.
func replace(path, dir string, data []byte, mode fs.FileMode) error {
	tmp, err := os.CreateTemp(dir, ".sub1-*")
	if err != nil {
		return createError(dir, err)
	}
	// Once the file is renamed there is nothing at its old name to remove.
	// One that cannot be removed after a failure stays behind, and the
	// failure is what is reported.
	defer os.Remove(tmp.Name())
	if err := fill(tmp, data); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return replaceError(err)
	}
	return nil
}

// fill writes data to f and closes it, whatever happens.
func fill(f *os.File, data []byte) error {
	// After the Close below this one does nothing, and after a failure the
	// failure is what there is to report.
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		return err
	}
	// Flush to disk before the rename so a crash after the rename cannot
	// leave an empty file at path. Killing the process alone does not lose
	// buffered data; this guards against power loss and OS crashes.
	if err := f.Sync(); err != nil {
		return err
	}
	return f.Close()
}

// syncDir persists a rename in dir. Best effort: some filesystems reject
// fsync on a directory, and the rename has already happened.
func syncDir(dir string) {
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	defer d.Close()
	_ = d.Sync()
}
