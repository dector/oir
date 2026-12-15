// Package link maintains the user-facing symlinks in a bin directory.
package link

import (
	"fmt"
	"os"
	"path/filepath"
)

type linkAction uint8

const (
	leaveLink linkAction = iota
	setLink
	replaceUnmanaged
)

// Ensure points linkPath at target and reports whether it changed.
// Unmanaged symlinks and regular files require explicit replacement, and are
// backed up unless noBackup is set. Other file types are never replaced.
func Ensure(target, linkPath string, owned func(string) bool, replace, noBackup bool) (bool, error) {
	action, err := checkExisting(linkPath, target, owned, replace)
	if err != nil || action == leaveLink {
		return false, err
	}

	if err := os.MkdirAll(filepath.Dir(linkPath), 0o755); err != nil {
		return false, err
	}

	tmp, err := reserveTempName(linkPath)
	if err != nil {
		return false, err
	}
	if err := os.Symlink(target, tmp); err != nil {
		return false, err
	}

	defer os.Remove(tmp)

	// Recheck after staging so the backup decision uses the current path.
	action, err = checkExisting(linkPath, target, owned, replace)
	if err != nil || action == leaveLink {
		return false, err
	}
	if action == replaceUnmanaged && !noBackup {
		if err := Backup(linkPath); err != nil {
			return false, err
		}
	}
	if err := os.Rename(tmp, linkPath); err != nil {
		return false, err
	}

	return true, nil
}

// Check reports whether Ensure would refuse to replace an existing path.
// Pass an empty target to check ownership before the target is known.
func Check(target, linkPath string, owned func(string) bool, replace bool) error {
	_, err := checkExisting(linkPath, target, owned, replace)
	return err
}

func checkExisting(linkPath, target string, owned func(string) bool, replace bool) (linkAction, error) {
	existing, err := os.Lstat(linkPath)
	switch {
	case os.IsNotExist(err):
		return setLink, nil
	case err != nil:
		return leaveLink, err
	}

	if existing.Mode()&os.ModeSymlink == 0 {
		if !existing.Mode().IsRegular() {
			return leaveLink, fmt.Errorf("refusing to replace %s: not a regular file or symlink", linkPath)
		}
		if replace {
			return replaceUnmanaged, nil
		}
		return leaveLink, fmt.Errorf("refusing to replace %s: it is a regular file, not an oir-managed symlink (use --replace to override)", linkPath)
	}

	current, err := os.Readlink(linkPath)
	if err != nil {
		return leaveLink, err
	}
	if !filepath.IsAbs(current) {
		current = filepath.Join(filepath.Dir(linkPath), current)
	}
	current = filepath.Clean(current)

	if target != "" && current == filepath.Clean(target) {
		return leaveLink, nil
	}
	if owned(current) {
		return setLink, nil
	}
	if replace {
		return replaceUnmanaged, nil
	}
	return leaveLink, fmt.Errorf("refusing to replace %s: it points outside the oir store (-> %s) (use --replace to override)", linkPath, current)
}

// Backup preserves path at the first free numbered sibling path. A hard link
// preserves a regular file across the subsequent atomic rename; a symlink is
// copied without following it. Neither operation overwrites an earlier backup.
func Backup(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("backup %s: %w", path, err)
	}

	create := func(dst string) error { return os.Link(path, dst) }
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(path)
		if err != nil {
			return fmt.Errorf("backup %s: %w", path, err)
		}
		create = func(dst string) error { return os.Symlink(target, dst) }
	} else if !info.Mode().IsRegular() {
		return fmt.Errorf("backup %s: not a regular file or symlink", path)
	}

	for n := 1; ; n++ {
		dst := fmt.Sprintf("%s.oir-bk-%d", path, n)
		if err := create(dst); !os.IsExist(err) {
			if err != nil {
				return fmt.Errorf("backup %s to %s: %w", path, dst, err)
			}
			return nil
		}
	}
}

// reserveTempName creates a unique sibling path for an atomic symlink swap.
func reserveTempName(linkPath string) (string, error) {
	dir := filepath.Dir(linkPath)

	f, err := os.CreateTemp(dir, filepath.Base(linkPath)+".tmp-*")
	if err != nil {
		return "", err
	}
	name := f.Name()
	f.Close()

	if err := os.Remove(name); err != nil {
		return "", err
	}

	return name, nil
}
