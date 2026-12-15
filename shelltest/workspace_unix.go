//go:build !windows

package shelltest

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

const boundaryHelperPath = boundaryDirectory + "/gate"

func prepareWorkspace(workspace string) error {
	if err := os.Chmod(workspace, privateDirectoryMode); err != nil {
		failure := workspaceError{
			operation: makeWorkspacePrivate,
			cause:     err,
		}
		return failure
	}
	return nil
}

func createWorkspaceFile(workspace, relative string, source io.Reader) error {
	materialize := func(parent int, leaf string) error { return materializeLeaf(parent, leaf, relative, source, dataFile) }
	return withWorkspaceParent(workspace, relative, materialize)
}

// ensureWorkspaceDirectory opens a real contained directory or creates it.
func ensureWorkspaceDirectory(workspace, relative string) error {
	operation := func(parent int, leaf string) error {
		fd, err := unix.Openat(parent, leaf, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
		if errors.Is(err, unix.ENOENT) {
			if err := unix.Mkdirat(parent, leaf, privateDirectoryMode); err != nil {
				failure := workspaceError{
					operation: prepareStartupPath,
					path:      relative,
					cause:     err,
				}
				return failure
			}
			fd, err = unix.Openat(parent, leaf, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
		}
		if err != nil {
			failure := workspaceError{
				operation: prepareStartupPath,
				path:      relative,
				cause:     err,
			}
			return failure
		}
		if err := unix.Close(fd); err != nil {
			failure := workspaceError{
				operation: closeWorkspaceDirectory,
				path:      relative,
				cause:     err,
			}
			return failure
		}
		return nil
	}
	return withWorkspaceParent(workspace, relative, operation)
}

// replaceWorkspaceFile removes only the contained directory entry. It never
// follows a symlink or modifies a hard-linked file's contents.
func replaceWorkspaceFile(workspace, relative string) error {
	operation := func(parent int, leaf string) error {
		if err := unix.Unlinkat(parent, leaf, 0); err != nil && !errors.Is(err, unix.ENOENT) {
			failure := workspaceError{
				operation: prepareStartupPath,
				path:      relative,
				cause:     err,
			}
			return failure
		}
		source := bytes.NewReader(nil)
		return materializeLeaf(parent, leaf, relative, source, dataFile)
	}
	return withWorkspaceParent(workspace, relative, operation)
}

func copyWorkspaceExecutable(workspace, relative, source string) (result error) {
	input, err := os.Open(source) // #nosec G304 -- source is os.Executable(), not caller-authored workspace input.
	if err != nil {
		failure := workspaceError{
			operation: openHelperSource,
			cause:     err,
		}
		return failure
	}
	defer func() {
		if err := input.Close(); err != nil {
			failure := workspaceError{
				operation: closeHelperSource,
				cause:     err,
			}
			result = errors.Join(result, failure)
		}
	}()
	operation := func(parent int, leaf string) error {
		return materializeLeaf(parent, leaf, relative, input, helperExecutable)
	}
	return withWorkspaceParent(workspace, relative, operation)
}

// withWorkspaceParent opens the contained parent and delegates one leaf
// transaction to the caller.
func withWorkspaceParent(workspace, relative string, materialize func(parent int, leaf string) error) (result error) {
	root, err := unix.Open(workspace, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		failure := workspaceError{
			operation: openWorkspace,
			cause:     err,
		}
		return failure
	}
	var parentErr error
	defer func() {
		var rootErr error
		if err := unix.Close(root); err != nil {
			failure := workspaceError{
				operation: closeWorkspace,
				cause:     err,
			}
			rootErr = failure
		}
		if parentErr != nil || rootErr != nil {
			result = errors.Join(result, parentErr, rootErr)
		}
	}()
	parent, leaf, cleanup, err := openParent(root, relative)
	if err != nil {
		return err
	}
	defer func() {
		parentErr = cleanup()
	}()
	return materialize(parent, leaf)
}

// materializeLeaf owns the exclusive-create, content, close and
// rollback transaction for one contained leaf on Unix.
func materializeLeaf(parent int, leaf, relative string, source io.Reader, kind leafKind) (result error) {
	mode := uint32(privateFileMode)
	if kind == helperExecutable {
		mode = privateExecutableMode
	}
	fd, err := unix.Openat(parent, leaf, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC|unix.O_NOFOLLOW, mode)
	if err != nil {
		failure := leafError{
			operation: createLeaf,
			kind:      kind,
			path:      relative,
			cause:     err,
		}
		return failure
	}
	file := os.NewFile(uintptr(fd), leaf)
	if file == nil {
		closeErr := unix.Close(fd)
		removeErr := unix.Unlinkat(parent, leaf, 0)
		failure := leafError{
			operation: adoptLeaf,
			kind:      kind,
			path:      relative,
		}
		if closeErr == nil && removeErr == nil {
			return failure
		}
		if closeErr != nil {
			closeErr = leafError{
				operation: closeLeaf,
				kind:      kind,
				path:      relative,
				cause:     closeErr,
			}
		}
		if removeErr != nil {
			removeErr = workspaceError{
				operation: rollbackWorkspaceLeaf,
				path:      relative,
				cause:     removeErr,
			}
		}
		return errors.Join(failure, closeErr, removeErr)
	}
	remove := true
	defer func() {
		var failures []error
		if file != nil {
			if err := file.Close(); err != nil {
				failure := leafError{
					operation: closeLeaf,
					kind:      kind,
					path:      relative,
					cause:     err,
				}
				failures = append(failures, failure)
			}
		}
		if remove {
			if err := unix.Unlinkat(parent, leaf, 0); err != nil && !errors.Is(err, unix.ENOENT) {
				failure := workspaceError{
					operation: rollbackWorkspaceLeaf,
					path:      relative,
					cause:     err,
				}
				failures = append(failures, failure)
			}
		}
		if len(failures) != 0 {
			causes := make([]error, 1+len(failures))
			causes[0] = result
			copy(causes[1:], failures)
			result = errors.Join(causes...)
		}
	}()
	if _, err := io.Copy(file, source); err != nil {
		failure := leafError{
			operation: writeLeaf,
			kind:      kind,
			path:      relative,
			cause:     err,
		}
		return failure
	}
	err = file.Close()
	file = nil
	if err != nil {
		failure := leafError{
			operation: closeLeaf,
			kind:      kind,
			path:      relative,
			cause:     err,
		}
		return failure
	}
	remove = false
	return nil
}

func removeWorkspaceFile(workspace, relative string) error {
	return removePath(workspace, relative, 0)
}

func removeWorkspaceDirectory(workspace, relative string) error {
	return removePath(workspace, relative, unix.AT_REMOVEDIR)
}

func removePath(workspace, relative string, flags int) error {
	remove := func(parent int, leaf string) error {
		if err := unix.Unlinkat(parent, leaf, flags); err != nil {
			failure := workspaceError{
				operation: removeWorkspacePath,
				path:      relative,
				cause:     err,
			}
			return failure
		}
		return nil
	}
	return withWorkspaceParent(workspace, relative, remove)
}

func openParent(root int, relative string) (int, string, func() error, error) {
	clean := filepath.Clean(relative)
	parts := strings.Split(clean, string(filepath.Separator))
	if parts[len(parts)-1] == "" {
		return -1, "", nil, errEmptyWorkspacePath
	}

	parent := root
	opened := make([]int, 0, len(parts)-1)
	cleanup := func() error {
		var failures []error
		for _, descriptor := range slices.Backward(opened) {
			if err := unix.Close(descriptor); err != nil {
				failure := workspaceError{
					operation: closeWorkspaceDirectory,
					cause:     err,
				}
				failures = append(failures, failure)
			}
		}
		return errors.Join(failures...)
	}
	for _, component := range parts[:len(parts)-1] {
		descriptor, err := unix.Openat(parent, component, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
		if errors.Is(err, unix.ENOENT) {
			if err := unix.Mkdirat(parent, component, privateDirectoryMode); err != nil {
				cleanupErr := cleanup()
				failure := workspaceError{
					operation: createWorkspaceDirectory,
					path:      component,
					cause:     err,
				}
				if cleanupErr == nil {
					return -1, "", nil, failure
				}
				return -1, "", nil, errors.Join(failure, cleanupErr)
			}
			descriptor, err = unix.Openat(parent, component, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
		}
		if err != nil {
			cleanupErr := cleanup()
			failure := workspaceError{
				operation: openWorkspaceDirectory,
				path:      component,
				cause:     err,
			}
			if cleanupErr == nil {
				return -1, "", nil, failure
			}
			return -1, "", nil, errors.Join(failure, cleanupErr)
		}
		opened = append(opened, descriptor)
		parent = descriptor
	}
	return parent, parts[len(parts)-1], cleanup, nil
}
